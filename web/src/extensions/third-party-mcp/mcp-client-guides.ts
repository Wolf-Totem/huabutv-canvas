export type MCPAuthMode = "bearer" | "oauth";

export type MCPClientId = "trae" | "workbuddy" | "qoder" | "cherry-studio" | "codex" | "claude-code" | "cursor" | "antigravity" | "openclaw" | "json";

export type MCPClientOption = {
    id: MCPClientId;
    label: string;
    hint: string;
};

export const MCP_CLIENT_OPTIONS: readonly MCPClientOption[] = [
    { id: "trae", label: "Trae", hint: "打开 Trae 右上角「设置 → MCP → 添加 → 手动添加」，粘贴下方配置并保存即可。" },
    { id: "workbuddy", label: "WorkBuddy", hint: "打开 WorkBuddy「设置 → MCP 工具 → 新增自定义 MCP」，选择 Streamable HTTP 并粘贴配置。" },
    { id: "qoder", label: "Qoder", hint: "在 Qoder「设置 → MCP 服务 → 手动编辑 JSON」中粘贴下方配置并保存。" },
    { id: "cherry-studio", label: "Cherry Studio", hint: "在 Cherry Studio「设置 → MCP 服务器 → 从 JSON 导入」中粘贴下方配置。" },
    { id: "codex", label: "Codex", hint: "在终端执行下方命令，或在 ~/.codex/config.toml 中添加该远程 MCP 服务。" },
    { id: "claude-code", label: "Claude Code", hint: "在终端执行下方 claude mcp add 命令，即可直接调用画布生图生视频与短剧制作。" },
    { id: "cursor", label: "Cursor", hint: "写入 ~/.cursor/mcp.json（或项目目录 .cursor/mcp.json）后重启 Cursor。" },
    { id: "antigravity", label: "Antigravity", hint: "在 Antigravity「MCP Servers → Manage → View raw config」中添加下方配置。" },
    { id: "openclaw", label: "OpenClaw", hint: "在 OpenClaw 的 MCP 服务器配置文件中添加下方 JSON 并重载。" },
    { id: "json", label: "MCP JSON", hint: "适用于所有支持远程 Streamable HTTP（MCP 2025-03-26）协议的第三方智能体客户端。" },
];

export type MCPCapabilityHighlight = {
    id: "models" | "drama" | "assets" | "sync";
    title: string;
    description: string;
};

export const MCP_CAPABILITY_HIGHLIGHTS: readonly MCPCapabilityHighlight[] = [
    {
        id: "models",
        title: "全模型生图与生视频",
        description: "自动发现当前账号已启用的生图与生视频模型，按站内分组价格计费，支持文生图、图生图、文生视频与首尾帧参考。",
    },
    {
        id: "drama",
        title: "短剧制作全流程协作",
        description: "直接读取短剧项目、分集剧本、分镜列表与角色设定，支持新建短剧草稿、修改镜头台词/提示词及按段触发视频生成。",
    },
    {
        id: "assets",
        title: "资产库与参考图联动",
        description: "直接检索画布资产库中的角色、场景、道具与成图参考，让外部 Agent 在多镜创作时保持人物与画风高度一致。",
    },
    {
        id: "sync",
        title: "异步同步与防烧钱保护",
        description: "外部工具发起的任务自动回存资产库并记入积分流水，每个密钥都可单独设置每日积分上限、每分钟限流与一键吊销。",
    },
];

export type MCPPromptTemplate = {
    id: string;
    badge: string;
    title: string;
    buildPrompt: (brandName: string) => string;
};

export const MCP_PROMPT_TEMPLATES: readonly MCPPromptTemplate[] = [
    {
        id: "commercial",
        badge: "画布素材",
        title: "文生图转视频广告短片",
        buildPrompt: (brandName) => `请通过「${brandName}」的三方智能体mcp 先查询可用的图片与视频模型，再为我的新产品生成一张 16:9 电影感首帧海报，确认构图后用它继续生成一段 5 秒广告短片。`,
    },
    {
        id: "drama-edit",
        badge: "短剧制作",
        title: "读取短剧分集并精修分镜出片",
        buildPrompt: (brandName) => `请通过「${brandName}」的三方智能体mcp 列出我的短剧项目，读取最新一集的分镜和角色设定；把第 1 镜的画面动作润色得更有电影张力后保存，再只对第 1 段（segmentIndex=0）触发视频生成。`,
    },
    {
        id: "drama-create",
        badge: "短剧制作",
        title: "从故事大纲新建短剧草稿",
        buildPrompt: (brandName) => `请把下面这段故事改写成一集紧凑的竖屏短剧剧本，并调用「${brandName}」三方智能体mcp 的 create_drama_project 为我新建一部 9:16 短剧草稿（先设 start=false 保存为草稿，方便我审核后再开拍）。`,
    },
];

export type MCPTutorialStep = {
    step: number;
    title: string;
    summary: string;
    tip?: string;
};

export const MCP_TUTORIAL_STEPS: readonly MCPTutorialStep[] = [
    {
        step: 1,
        title: "生成一把「防烧钱」专属密钥",
        summary: "在上方「密钥与防烧钱限额管理」里填一个好认的名字（比如“我的 Trae”），设置每日积分上限（新手建议 50–200，超过当天自动拦停）与每分钟频率上限，点「生成专属密钥」。",
        tip: "生成后系统会自动把密钥填进最上方的配置框，不用手抄也不容易漏字符。",
    },
    {
        step: 2,
        title: "一键复制并粘进外部 AI 工具",
        summary: "回到页面顶部的客户端标签，选择你正在用的工具（Trae / WorkBuddy / Qoder / Cherry Studio / Cursor / Claude Code / Antigravity / Codex 等），点「一键复制」并按提示粘贴保存。",
        tip: "国产工具优先选「专属密钥（推荐）」，兼容率 100%；Cursor、Claude Code、Codex 也支持「OAuth 2.1 免密」弹窗授权。",
    },
    {
        step: 3,
        title: "先发一句不花钱的测试指令验证连通",
        summary: "在外部 AI 对话框里发送下方的测试话术。只要它准确报出你的账号余额、模型列表或短剧项目，就说明连接完全成功。",
    },
    {
        step: 4,
        title: "开始生图、做短剧，并随时查账或急停",
        summary: "生成出的图片和视频会自动存进画布「资产库」和「任务记录」，短剧改动会直接同步到「短剧制作台」。页面底部可查看近 30 条调用明细，点击「吊销」1 秒即失效。",
    },
];

export type MCPToolDirectoryItem = {
    name: string;
    category: "media" | "drama";
    label: string;
    billing: "free" | "paid";
    description: string;
};

export const MCP_TOOL_DIRECTORY: readonly MCPToolDirectoryItem[] = [
    { name: "get_account_status", category: "media", label: "查账号与余额", billing: "free", description: "查看当前登录账号、分组、可用积分及该密钥今日已用限额" },
    { name: "list_models", category: "media", label: "查可用模型", billing: "free", description: "列出当前账号已启用的图片/视频模型、规格与价格" },
    { name: "list_references", category: "media", label: "搜资产库参考图", billing: "free", description: "检索画布资产库里的图片/视频/音频，供生成时作为参考传入" },
    { name: "generate_image", category: "media", label: "文生图 / 图生图", billing: "paid", description: "提交图片生成任务，支持参考图与比例/分辨率参数，成品回存资产库" },
    { name: "generate_video", category: "media", label: "文生视频 / 图生视频", billing: "paid", description: "提交视频生成任务，支持首尾帧与参考素材，成品回存资产库" },
    { name: "get_task_status", category: "media", label: "查任务进度与成品", billing: "free", description: "轮询获取异步任务进度和最终媒体访问链接（支持最多 15 秒短等待）" },
    { name: "list_tasks", category: "media", label: "查最近任务列表", billing: "free", description: "查看近期图片/视频生成记录与状态" },
    { name: "list_dramas", category: "drama", label: "列出短剧项目", billing: "free", description: "搜索和列出当前账号下的全部短剧作品与进度状态" },
    { name: "get_drama_summary", category: "drama", label: "看短剧总览与分集", billing: "free", description: "读取短剧设置、全部分集列表（含 episodeId 与出片统计）" },
    { name: "list_drama_cast", category: "drama", label: "看角色/场景/道具资产", billing: "free", description: "读取短剧的角色、场景、道具设定与参考图状态" },
    { name: "get_drama_episode", category: "drama", label: "读单集分镜与提示词", billing: "free", description: "查看指定分集的全部镜头脚本（shots）与剧情段提示词（segments）" },
    { name: "create_drama_project", category: "drama", label: "新建短剧草稿/作品", billing: "paid", description: "默认 start=false 免费存为短剧草稿；明确 start=true 时按预设启动制作" },
    { name: "update_drama_shot", category: "drama", label: "改镜头台词与动作", billing: "free", description: "修改镜头的景别、运镜、动作描述、说话人、台词和时长" },
    { name: "update_drama_segment_prompt", category: "drama", label: "改剧情段视频提示词", billing: "free", description: "直接修改指定剧情段的最终视频提示词（传空可恢复 AI 原稿）" },
    { name: "generate_drama_segments", category: "drama", label: "按段生成分镜视频", billing: "paid", description: "对选中的剧情段触发视频生成或 AI 重写提示词，受日上限保护" },
];

export type MCPFaqItem = {
    question: string;
    answer: string;
};

export const MCP_FAQ_ITEMS: readonly MCPFaqItem[] = [
    {
        question: "「专属密钥」和「OAuth 2.1 免密」应该选哪个？",
        answer: "日常优先选「专属密钥（推荐）」，Trae、WorkBuddy、Qoder、Cherry Studio、Cursor 等所有工具 100% 通用，贴进去马上就能用；如果你用新版 Cursor、Claude Code 或 Codex 且不想保存明文密钥，可以切到「OAuth 2.1 免密」，首次调用会弹浏览器点一次同意即可。",
    },
    {
        question: "外部 AI 会不会陷入死循环把我的积分全部烧光？",
        answer: "不会。每把密钥都可以单独设置「每日积分上限」（北京时间每天 00:00 自动清零）和「每分钟调用上限」，超出立即拦截报错；短剧新建默认存草稿不自动开拍，且你随时可以在本页点「吊销」1 秒切断连接。",
    },
    {
        question: "外部 AI 生成的图片视频、改过的短剧分镜会存在哪？",
        answer: "全部实时沉淀在你当前的画布账号里：单图和单视频自动进「资产库」和「任务记录」；新建或修改的短剧分镜会直接同步在「短剧制作」对应项目里，打开网页就能接着精修和剪辑。",
    },
];

export function buildMCPQuickTestPrompt(brandName: string): string {
    return `请调用「${brandName}」的三方智能体mcp，先查一下我的当前账号余额、可用生图和生视频模型，再列出我现有的短剧项目列表（只查询，不要生成任务）。`;
}

export function buildMCPClientConfig(clientId: MCPClientId, mode: MCPAuthMode, mcpUrl: string, tokenPlaceholder: string, brandName: string): string {
    const endpoint = mcpUrl || (typeof window !== "undefined" ? `${window.location.origin}/mcp-service/mcp` : "https://your-domain.example/mcp-service/mcp");
    const token = tokenPlaceholder || "<粘贴下方生成的专属密钥>";
    const serverKey = "huabu";

    if (mode === "oauth") {
        if (clientId === "codex") {
            return [
                `请帮我接入「${brandName}」三方智能体mcp，让我可以直接通过对话生成图片、视频和协作制作短剧：`,
                "",
                `1. 添加远程 MCP 服务：codex mcp add ${serverKey} --url ${endpoint}`,
                `2. 首次调用工具时会弹出浏览器，直接确认授权你的「${brandName}」账号即可。`,
            ].join("\n");
        }
        if (clientId === "claude-code") {
            return [`# 在终端执行以下命令，首次连接会自动打开浏览器完成 OAuth 2.1 授权`, `claude mcp add --transport http ${serverKey} ${endpoint}`].join("\n");
        }
        if (clientId === "trae") {
            return JSON.stringify(
                {
                    mcpServers: {
                        [serverKey]: {
                            type: "http",
                            url: endpoint,
                        },
                    },
                },
                null,
                2,
            );
        }
        if (clientId === "workbuddy") {
            return JSON.stringify(
                {
                    mcpServers: {
                        [serverKey]: {
                            transport: "streamable-http",
                            url: endpoint,
                        },
                    },
                },
                null,
                2,
            );
        }
        if (clientId === "cherry-studio") {
            return JSON.stringify(
                {
                    mcpServers: {
                        [serverKey]: {
                            type: "streamableHttp",
                            url: endpoint,
                        },
                    },
                },
                null,
                2,
            );
        }
        return JSON.stringify(
            {
                mcpServers: {
                    [serverKey]: {
                        url: endpoint,
                    },
                },
            },
            null,
            2,
        );
    }

    if (clientId === "codex") {
        return [`# 写入 ~/.codex/config.toml（直接生效，无需弹窗授权）`, `[mcp_servers.${serverKey}]`, `url = "${endpoint}"`, `http_headers = { Authorization = "Bearer ${token}" }`].join("\n");
    }
    if (clientId === "claude-code") {
        return [`# 在终端执行以下命令完成接入`, `claude mcp add --transport http ${serverKey} ${endpoint} \\`, `  --header "Authorization: Bearer ${token}"`].join("\n");
    }
    if (clientId === "workbuddy") {
        return JSON.stringify(
            {
                mcpServers: {
                    [serverKey]: {
                        transport: "streamable-http",
                        url: endpoint,
                        headers: {
                            Authorization: `Bearer ${token}`,
                        },
                    },
                },
            },
            null,
            2,
        );
    }
    if (clientId === "cherry-studio") {
        return JSON.stringify(
            {
                mcpServers: {
                    [serverKey]: {
                        type: "streamableHttp",
                        url: endpoint,
                        headers: {
                            Authorization: `Bearer ${token}`,
                        },
                    },
                },
            },
            null,
            2,
        );
    }
    if (clientId === "trae" || clientId === "qoder") {
        return JSON.stringify(
            {
                mcpServers: {
                    [serverKey]: {
                        type: "http",
                        url: endpoint,
                        headers: {
                            Authorization: `Bearer ${token}`,
                        },
                    },
                },
            },
            null,
            2,
        );
    }
    return JSON.stringify(
        {
            mcpServers: {
                [serverKey]: {
                    url: endpoint,
                    headers: {
                        Authorization: `Bearer ${token}`,
                    },
                },
            },
        },
        null,
        2,
    );
}
