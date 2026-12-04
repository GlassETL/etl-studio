package catalog

// TypeInfo describes a connection kind for visualization forms (Chinese labels, no raw JSON).
type TypeInfo struct {
	Type         string   `json:"type"`
	TitleZH      string   `json:"title_zh"`
	Description  string   `json:"description_zh"`
	SecretFields []string `json:"secret_fields"`
	Fields       []Field  `json:"fields"`
}

type Field struct {
	Name     string `json:"name"`
	LabelZH  string `json:"label_zh"`
	Widget   string `json:"widget"`
	Example  string `json:"example,omitempty"`
	Required bool   `json:"required"`
	Secret   bool   `json:"secret,omitempty"`
	HelpZH   string `json:"help_zh,omitempty"`
}

func ConnectionTypes() []TypeInfo {
	return []TypeInfo{
		{Type: "mysql", TitleZH: "MySQL", Description: "关系型数据库，适合业务表和已有报表数据。", SecretFields: []string{"password"}, Fields: []Field{
			{Name: "host", LabelZH: "主机", Widget: "text", Example: "127.0.0.1", Required: true},
			{Name: "port", LabelZH: "端口", Widget: "number", Example: "3306", Required: true},
			{Name: "username", LabelZH: "用户名", Widget: "text", Example: "etl", Required: true},
			{Name: "password", LabelZH: "密码", Widget: "password", Required: false, Secret: true, HelpZH: "密码只在保存或测试时提交，之后不会再显示。"},
			{Name: "database", LabelZH: "默认数据库", Widget: "text", Example: "sales", Required: false},
		}},
		{Type: "mongodb", TitleZH: "MongoDB", Description: "文档数据库，集合会展开为表格预览。", SecretFields: []string{"password", "uri"}, Fields: []Field{
			{Name: "host", LabelZH: "主机", Widget: "text", Example: "127.0.0.1", Required: false, HelpZH: "也可以改用下方的连接 URI（高级）。"},
			{Name: "port", LabelZH: "端口", Widget: "number", Example: "27017", Required: false},
			{Name: "username", LabelZH: "用户名", Widget: "text", Required: false},
			{Name: "password", LabelZH: "密码", Widget: "password", Secret: true, HelpZH: "密码不会回传到浏览器。"},
			{Name: "database", LabelZH: "数据库", Widget: "text", Example: "etl", Required: false},
			{Name: "uri", LabelZH: "连接 URI（高级）", Widget: "password", Secret: true, HelpZH: "可选。若填写则优先生效，内容不会回传。"},
		}},
		{Type: "feishu", TitleZH: "飞书", Description: "用于飞书多维表格和电子表格。应用密钥不会回传。", SecretFields: []string{"app_secret"}, Fields: []Field{
			{Name: "app_id", LabelZH: "应用 App ID", Widget: "text", Example: "cli_xxx", Required: true},
			{Name: "app_secret", LabelZH: "应用密钥", Widget: "password", Required: true, Secret: true, HelpZH: "只在保存或测试时提交，之后不会显示。"},
			{Name: "base_url", LabelZH: "API 地址（高级）", Widget: "text", Example: "https://open.feishu.cn", Required: false},
		}},
		{Type: "clickhouse", TitleZH: "ClickHouse", Description: "可选的分析库输出或已有表浏览。它不是默认或唯一落库方式；也可使用 Parquet、CSV、对象存储或数据集发布。", SecretFields: []string{"password"}, Fields: []Field{
			{Name: "host", LabelZH: "主机", Widget: "text", Example: "127.0.0.1", Required: true},
			{Name: "port", LabelZH: "端口", Widget: "number", Example: "9000", Required: true},
			{Name: "username", LabelZH: "用户名", Widget: "text", Example: "default", Required: true},
			{Name: "password", LabelZH: "密码", Widget: "password", Secret: true, HelpZH: "密码不会回传到浏览器。"},
			{Name: "database", LabelZH: "默认数据库", Widget: "text", Example: "dwd", Required: false},
		}},
		{Type: "s3", TitleZH: "对象存储（S3 / RustFS）", Description: "S3 兼容对象存储，用于读写 Parquet 或 CSV。与本地文件、数据集发布、ClickHouse 并列，不是附属路径。", SecretFields: []string{"access_key", "secret_key"}, Fields: []Field{
			{Name: "endpoint", LabelZH: "端点", Widget: "text", Example: "http://127.0.0.1:19000", Required: true, HelpZH: "S3 兼容 API 地址，例如本机 RustFS。"},
			{Name: "region", LabelZH: "区域", Widget: "text", Example: "us-east-1", Required: false},
			{Name: "bucket", LabelZH: "默认桶", Widget: "text", Example: "etl", Required: false},
			{Name: "access_key", LabelZH: "Access Key", Widget: "password", Required: true, Secret: true, HelpZH: "只在保存或测试时提交，之后不会显示。"},
			{Name: "secret_key", LabelZH: "Secret Key", Widget: "password", Required: true, Secret: true, HelpZH: "密钥不会回传到浏览器。"},
			{Name: "path_style", LabelZH: "使用路径风格（RustFS 等需开启）", Widget: "boolean", Example: "true", Required: false},
			{Name: "use_tls", LabelZH: "使用 TLS", Widget: "boolean", Example: "false", Required: false},
		}},
	}
}

type DatasetType struct {
	Type        string  `json:"type"`
	TitleZH     string  `json:"title_zh"`
	Category    string  `json:"category"`
	NeedsFile   bool    `json:"needs_file"`
	NeedsConn   bool    `json:"needs_connection"`
	ConnType    string  `json:"connection_type,omitempty"`
	Fields      []Field `json:"fields"`
	Description string  `json:"description_zh"`
}

func DatasetTypes() []DatasetType {
	return []DatasetType{
		{Type: "file.csv", TitleZH: "CSV 文件", Category: "file", NeedsFile: true, Description: "从已上传的 CSV 文件创建数据集。", Fields: []Field{{Name: "path", LabelZH: "文件", Widget: "file-select", Required: true, Example: "data/orders.csv"}}},
		{Type: "file.parquet", TitleZH: "Parquet 文件", Category: "file", NeedsFile: true, Description: "从已上传的 Parquet 文件创建数据集。", Fields: []Field{{Name: "path", LabelZH: "文件", Widget: "file-select", Required: true}}},
		{Type: "file.excel", TitleZH: "Excel 文件", Category: "file", NeedsFile: true, Description: "从已上传的 Excel 工作表创建数据集。", Fields: []Field{{Name: "path", LabelZH: "文件", Widget: "file-select", Required: true}, {Name: "sheet", LabelZH: "工作表（可选）", Widget: "text", Example: "Sheet1"}}},
		{Type: "file.json", TitleZH: "JSON 文件", Category: "file", NeedsFile: true, Description: "从已上传的 JSON 文件创建数据集。", Fields: []Field{{Name: "path", LabelZH: "文件", Widget: "file-select", Required: true}}},
		{Type: "mysql.table", TitleZH: "MySQL 表", Category: "connection", NeedsConn: true, ConnType: "mysql", Description: "选择已有 MySQL 连接中的一张表。", Fields: []Field{{Name: "database", LabelZH: "数据库", Widget: "text", Required: false}, {Name: "table", LabelZH: "数据表", Widget: "resource-select", Required: true}}},
		{Type: "mongodb.collection", TitleZH: "MongoDB 集合", Category: "connection", NeedsConn: true, ConnType: "mongodb", Description: "选择 MongoDB 集合并预览为表格。", Fields: []Field{{Name: "database", LabelZH: "数据库", Widget: "text"}, {Name: "collection", LabelZH: "集合", Widget: "resource-select", Required: true}}},
		{Type: "feishu.bitable", TitleZH: "飞书多维表格", Category: "connection", NeedsConn: true, ConnType: "feishu", Description: "选择飞书多维表格中的一张数据表。", Fields: []Field{{Name: "app_token", LabelZH: "多维表格 App Token", Widget: "text", Required: true}, {Name: "table_id", LabelZH: "数据表 ID", Widget: "text", Required: true}}},
		{Type: "feishu.sheet", TitleZH: "飞书电子表格", Category: "connection", NeedsConn: true, ConnType: "feishu", Description: "选择飞书电子表格中的工作表。", Fields: []Field{{Name: "spreadsheet_token", LabelZH: "电子表格 Token", Widget: "text", Required: true}, {Name: "sheet_id", LabelZH: "工作表 ID（可选）", Widget: "text"}}},
		{Type: "s3.object", TitleZH: "对象存储对象", Category: "connection", NeedsConn: true, ConnType: "s3", Description: "从已配置的 S3 / RustFS 连接读取一个对象（Parquet、CSV 或 JSON）。", Fields: []Field{{Name: "bucket", LabelZH: "桶名称", Widget: "text", Required: false}, {Name: "key", LabelZH: "对象键", Widget: "text", Required: true, Example: "runs/{run_id}/sales.parquet"}, {Name: "format", LabelZH: "格式", Widget: "text", Example: "parquet"}}},
		{Type: "etl.published", TitleZH: "ETL 发布结果", Category: "published", Description: "把一次成功运行的节点产物发布为可复用的版本化数据集。发布失败时仍使用旧版本。", Fields: []Field{{Name: "run_id", LabelZH: "来源运行", Widget: "run-select", Required: true}, {Name: "node_id", LabelZH: "节点", Widget: "text", Required: true, Example: "output"}, {Name: "port", LabelZH: "端口", Widget: "text", Required: false, Example: "out"}}},
	}
}
