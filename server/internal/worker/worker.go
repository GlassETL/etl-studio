package worker

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"github.com/GlassETL/etl-studio/server/internal/enginecli"
	"github.com/GlassETL/etl-studio/server/internal/store"
)

// Runner executes a frozen workflow version by shelling out to the ETL Engine CLI.
type Runner struct {
	Store     *store.Store
	Engine    *enginecli.Client
	DataDir   string
	FilesRoot func(projectID string) string
}

type Job struct {
	RunID             string
	ProjectID         string
	Definition        json.RawMessage
	FromNode          string
	ParentEngineRunID string
	ParentWorkspace   string
}

type ResumeJob = Job

func (r *Runner) Start(job Job) {
	go r.execute(job)
}

func (r *Runner) StartResume(job Job) {
	go r.execute(job)
}

func (r *Runner) execute(job Job) {
	ctx := context.Background()
	ws := filepath.Join(r.DataDir, "runs", job.RunID, "workspace")
	src := filepath.Join(r.DataDir, "runs", job.RunID, "src")
	if err := os.MkdirAll(ws, 0o750); err != nil {
		r.fail(ctx, job.RunID, "创建运行目录失败："+err.Error())
		return
	}
	if err := os.MkdirAll(src, 0o750); err != nil {
		r.fail(ctx, job.RunID, "创建源文件目录失败："+err.Error())
		return
	}
	// Copy project files so relative paths in the imported workflow resolve.
	if root := r.FilesRoot(job.ProjectID); root != "" {
		_ = copyTree(root, src)
	}
	wfPath := filepath.Join(src, "workflow.json")
	if err := os.WriteFile(wfPath, append(append([]byte{}, job.Definition...), '\n'), 0o640); err != nil {
		r.fail(ctx, job.RunID, "写入工作流失败："+err.Error())
		return
	}
	now := time.Now()
	_ = r.Store.UpdateRun(ctx, job.RunID, map[string]any{
		"status":         "running",
		"started_at":     now,
		"workspace_path": ws,
	})

	cmdCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	var cmd *exec.Cmd
	var err error
	if job.FromNode != "" && job.ParentEngineRunID != "" {
		ws = job.ParentWorkspace
		cmd, err = r.Engine.ResumeCommand(cmdCtx, job.ParentEngineRunID, job.FromNode, wfPath, ws, []string{src, ws})
	} else {
		cmd, err = r.Engine.RunCommand(cmdCtx, wfPath, ws, []string{src})
	}
	if err != nil {
		r.fail(ctx, job.RunID, err.Error())
		return
	}
	cmd.Dir = src
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	logFile, _ := os.Create(filepath.Join(r.DataDir, "runs", job.RunID, "engine.log"))
	if logFile != nil {
		defer logFile.Close()
		cmd.Stdout = logFile
		cmd.Stderr = logFile
	}
	if err := cmd.Start(); err != nil {
		r.fail(ctx, job.RunID, "启动引擎失败："+err.Error())
		return
	}

	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	ticker := time.NewTicker(200 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case err := <-done:
			r.indexOnce(ctx, job.RunID, ws)
			if err != nil && !terminalStatus(ctx, r.Store, job.RunID) {
				r.fail(ctx, job.RunID, "引擎进程退出："+err.Error())
			}
			return
		case <-ticker.C:
			r.indexOnce(ctx, job.RunID, ws)
			_ = r.Store.SetRunLease(ctx, job.RunID, "studio-worker", time.Now().Add(30*time.Second))
			// Honor cancel requested via status.
			run, _ := r.Store.Run(ctx, job.RunID)
			if run != nil && run.Status == "canceled" {
				if cmd.Process != nil {
					_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
				}
				cancel()
			}
		}
	}
}

func terminalStatus(ctx context.Context, st *store.Store, runID string) bool {
	run, err := st.Run(ctx, runID)
	if err != nil || run == nil {
		return false
	}
	switch run.Status {
	case "succeeded", "failed", "canceled":
		return true
	default:
		return false
	}
}

func (r *Runner) fail(ctx context.Context, runID, msg string) {
	now := time.Now()
	_ = r.Store.UpdateRun(ctx, runID, map[string]any{"status": "failed", "error": msg, "finished_at": now})
}

func (r *Runner) indexOnce(ctx context.Context, runID, workspace string) {
	runDir, err := findRunDir(workspace)
	if err != nil {
		return
	}
	eventsPath := filepath.Join(runDir, "events.jsonl")
	r.ingestEvents(ctx, runID, eventsPath)
	r.ingestReport(ctx, runID, filepath.Join(runDir, "report.json"))
	r.ingestManifest(ctx, runID, filepath.Join(runDir, "manifest.json"))
}

func findRunDir(workspace string) (string, error) {
	root := filepath.Join(workspace, "artifacts", "workflows")
	var found string
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d == nil || d.IsDir() {
			return nil
		}
		if d.Name() == "events.jsonl" || d.Name() == "report.json" {
			found = filepath.Dir(path)
			return io.EOF
		}
		return nil
	})
	if found == "" {
		return "", fmt.Errorf("run dir not ready")
	}
	return found, nil
}

func (r *Runner) ingestEvents(ctx context.Context, runID, path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		line := sc.Bytes()
		if len(line) == 0 {
			continue
		}
		var ev struct {
			Sequence int64  `json:"sequence"`
			RunID    string `json:"run_id"`
			Type     string `json:"type"`
			Status   string `json:"status"`
			NodeID   string `json:"node_id"`
			Port     string `json:"port"`
		}
		if err := json.Unmarshal(line, &ev); err != nil {
			continue
		}
		_ = r.Store.InsertEvent(ctx, runID, ev.Sequence, append([]byte(nil), line...))
		if ev.RunID != "" {
			_ = r.Store.UpdateRun(ctx, runID, map[string]any{"engine_run_id": ev.RunID})
		}
	}
}

func (r *Runner) ingestReport(ctx context.Context, runID, path string) {
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var rep struct {
		RunID      string     `json:"run_id"`
		Status     string     `json:"status"`
		StartedAt  *time.Time `json:"started_at"`
		FinishedAt *time.Time `json:"finished_at"`
		Error      *struct {
			Message string `json:"message"`
		} `json:"error"`
		Nodes map[string]struct {
			NodeID     string     `json:"node_id"`
			Type       string     `json:"type"`
			Status     string     `json:"status"`
			RowCount   *int64     `json:"row_count"`
			StartedAt  *time.Time `json:"started_at"`
			FinishedAt *time.Time `json:"finished_at"`
			Error      *struct {
				Message string `json:"message"`
			} `json:"error"`
		} `json:"nodes"`
	}
	if err := json.Unmarshal(b, &rep); err != nil {
		return
	}
	fields := map[string]any{}
	if rep.RunID != "" {
		fields["engine_run_id"] = rep.RunID
	}
	if rep.Status != "" {
		fields["status"] = rep.Status
	}
	if rep.StartedAt != nil {
		fields["started_at"] = *rep.StartedAt
	}
	if rep.FinishedAt != nil {
		fields["finished_at"] = *rep.FinishedAt
	}
	if rep.Error != nil && rep.Error.Message != "" {
		fields["error"] = rep.Error.Message
	}
	var nodes []store.RunNode
	for id, n := range rep.Nodes {
		nid := n.NodeID
		if nid == "" {
			nid = id
		}
		var typ *string
		if n.Type != "" {
			tt := n.Type
			typ = &tt
		}
		var errMsg *string
		if n.Error != nil && n.Error.Message != "" {
			m := n.Error.Message
			errMsg = &m
		}
		nodes = append(nodes, store.RunNode{
			NodeID: nid, Type: typ, Status: n.Status, RowCount: n.RowCount, Error: errMsg,
			StartedAt: n.StartedAt, FinishedAt: n.FinishedAt,
		})
	}
	// Persist node statuses before flipping the run to a terminal state so
	// clients never observe failed/succeeded with an incomplete node map.
	if err := r.Store.ApplyEngineReport(ctx, runID, fields, nodes); err != nil {
		for _, n := range nodes {
			_ = r.Store.UpsertRunNode(ctx, runID, n)
		}
		if len(fields) > 0 {
			_ = r.Store.UpdateRun(ctx, runID, fields)
		}
	}
}

func (r *Runner) ingestManifest(ctx context.Context, runID, path string) {
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var man struct {
		Items []struct {
			NodeID   string `json:"node_id"`
			Port     string `json:"port"`
			URI      string `json:"uri"`
			Checksum string `json:"checksum"`
			State    string `json:"state"`
			Bytes    *int64 `json:"bytes"`
			RowCount *int64 `json:"row_count"`
		} `json:"items"`
	}
	if err := json.Unmarshal(b, &man); err != nil {
		return
	}
	for _, it := range man.Items {
		var cs *string
		if it.Checksum != "" {
			c := it.Checksum
			cs = &c
		}
		_ = r.Store.UpsertArtifact(ctx, runID, store.Artifact{
			NodeID: it.NodeID, Port: it.Port, URI: it.URI, Checksum: cs, State: it.State,
			Size: it.Bytes, RowCount: it.RowCount,
		})
	}
}

func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o750)
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o640)
		if err != nil {
			return err
		}
		defer out.Close()
		_, err = io.Copy(out, in)
		return err
	})
}
