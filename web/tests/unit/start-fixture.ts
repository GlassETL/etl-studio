import { spawn, type ChildProcess } from "node:child_process";
import { createServer } from "node:net";
import path from "node:path";
import { fileURLToPath } from "node:url";

async function getFreePort(): Promise<number> {
  return new Promise((resolve, reject) => {
    const server = createServer();
    server.listen(0, "127.0.0.1", () => {
      const address = server.address();
      if (!address || typeof address === "string") {
        server.close();
        reject(new Error("无法分配端口"));
        return;
      }
      const port = address.port;
      server.close((error) => (error ? reject(error) : resolve(port)));
    });
    server.on("error", reject);
  });
}

export async function startFixtureProcess(): Promise<{ url: string; close: () => Promise<void> }> {
  const port = await getFreePort();
  const script = path.resolve(fileURLToPath(new URL("../../../fixtures/sse-server.mjs", import.meta.url)));
  const child: ChildProcess = spawn(process.execPath, [script], {
    env: { ...process.env, PORT: String(port), HOST: "127.0.0.1" },
    stdio: ["ignore", "pipe", "pipe"],
  });

  const url = `http://127.0.0.1:${port}`;
  const started = Date.now();
  let stderr = "";
  child.stderr?.on("data", (chunk) => {
    stderr += String(chunk);
  });

  while (Date.now() - started < 5000) {
    if (child.exitCode !== null) {
      throw new Error(`夹具进程提前退出（${child.exitCode}）：${stderr}`);
    }
    try {
      const response = await fetch(`${url}/health`);
      if (response.ok) {
        return {
          url,
          close: () =>
            new Promise((resolve) => {
              child.once("exit", () => resolve());
              child.kill("SIGTERM");
              setTimeout(() => {
                if (child.exitCode === null) child.kill("SIGKILL");
              }, 1000);
            }),
        };
      }
    } catch {
      await new Promise((resolve) => setTimeout(resolve, 50));
    }
  }
  child.kill("SIGKILL");
  throw new Error(`夹具服务未在 5 秒内就绪：${stderr}`);
}
