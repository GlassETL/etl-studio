export type DemoPort = {
  id: string;
  name: string;
  direction: "in" | "out";
};

export type DemoNodeType = {
  type: string;
  label: string;
  category: "input" | "transform" | "output";
  description: string;
  ports: DemoPort[];
};

/**
 * 画布演示节点。不是引擎 Registry 返回的目录。
 * 引擎目前只完成 M0，真实节点类型、端口与 schema 尚未注册。
 */
export const DEMO_NODE_TYPES: DemoNodeType[] = [
  {
    type: "demo.source.csv",
    label: "输入 CSV",
    category: "input",
    description: "演示输入节点，单输出端口。",
    ports: [{ id: "out", name: "out", direction: "out" }],
  },
  {
    type: "demo.transform.filter",
    label: "过滤",
    category: "transform",
    description: "演示过滤节点，单输入单输出。",
    ports: [
      { id: "in", name: "in", direction: "in" },
      { id: "out", name: "out", direction: "out" },
    ],
  },
  {
    type: "demo.transform.aggregate",
    label: "分组汇总",
    category: "transform",
    description: "演示汇总节点。",
    ports: [
      { id: "in", name: "in", direction: "in" },
      { id: "out", name: "out", direction: "out" },
    ],
  },
  {
    type: "demo.transform.join",
    label: "左右合并",
    category: "transform",
    description: "演示多端口：left / right 两个输入。",
    ports: [
      { id: "left", name: "left", direction: "in" },
      { id: "right", name: "right", direction: "in" },
      { id: "out", name: "out", direction: "out" },
    ],
  },
  {
    type: "demo.sink.parquet",
    label: "输出 Parquet",
    category: "output",
    description: "演示输出节点。不会真实写入存储。",
    ports: [{ id: "in", name: "in", direction: "in" }],
  },
];

export const DEMO_CATEGORY_LABELS: Record<DemoNodeType["category"], string> = {
  input: "输入",
  transform: "转换",
  output: "输出",
};

export const NODE_DND_MIME = "application/etl-studio-demo-node";
