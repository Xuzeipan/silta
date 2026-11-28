import type { FloatModel, Mode, SampleId } from "./types.ts";

/** Illustrative English a backend developer might select. Not a real log. */
export const sources = {
  term: "context deadline exceeded",
  logline: "dial tcp 10.1.2.3:6379: connect: connection refused",
  paragraph: `ERROR order-service checkout failed
the handler func (s *OrderService) Checkout hit context deadline exceeded
while waiting for the payment gateway
dial tcp 10.8.0.14:8443: connect: connection refused
retry did not run because the client context was already canceled`,
} as const;

/** Tokens that must stay in English in the Chinese result. */
export const keptEnglish = {
  term: [sources.term],
  logline: ["func (c *RedisClient) Get", "dial", "tcp", "connection refused"],
  paragraph: [
    "func (s *OrderService) Checkout",
    "context deadline exceeded",
    "dial",
    "tcp",
    "connection refused",
  ],
} as const;

const briefBody = "操作在规定时限内没有完成。";

const loglineBody =
  "在 func (c *RedisClient) Get 附近，dial tcp 到 10.1.2.3 的 6379 端口没有连上：connection refused。对端拒绝了这条连接。";

const paragraphBody =
  "订单服务结账失败。处理函数 func (s *OrderService) Checkout 在等待支付网关时遇到 context deadline exceeded。dial tcp 10.8.0.14:8443 的结果是 connection refused。客户端 context 已经取消，因此没有重试。";

export const concealedBody =
  "这是密码管理器里的隐藏剪贴板内容。Silta 不会读取，也不会翻译。";

export const localErrorBody =
  "无法连接本地 Ollama。模式仍是本地，没有改用在线接口。";

export const sampleLabel: Record<SampleId, string> = {
  term: "短词",
  logline: "一行日志",
  paragraph: "多行日志",
  concealed: "隐藏剪贴板",
};

/** The only channel name that should appear while this mode is selected. */
export function channelLabel(mode: Mode): string {
  return mode === "local" ? "本地 Ollama" : "在线";
}

export function buildTranslation(sampleId: Exclude<SampleId, "concealed">, mode: Mode): FloatModel {
  if (sampleId === "term") {
    return {
      kind: "brief",
      modeMarker: mode,
      producedMode: mode,
      title: "简要说明",
      source: sources.term,
      body: briefBody,
      provenance: channelLabel(mode),
      sampleId,
    };
  }
  if (sampleId === "logline") {
    return {
      kind: "full",
      modeMarker: mode,
      producedMode: mode,
      title: "全文翻译",
      source: sources.logline,
      body: loglineBody,
      provenance: channelLabel(mode),
      sampleId,
    };
  }
  return {
    kind: "full",
    modeMarker: mode,
    producedMode: mode,
    title: "全文翻译",
    source: sources.paragraph,
    body: paragraphBody,
    provenance: channelLabel(mode),
    sampleId,
  };
}

export function buildConcealed(mode: Mode): FloatModel {
  return {
    kind: "concealed",
    modeMarker: mode,
    producedMode: mode,
    title: "未翻译",
    source: "",
    body: concealedBody,
    provenance: "没有读取隐藏内容",
    sampleId: "concealed",
  };
}

export function buildLocalError(): FloatModel {
  return {
    kind: "local-error",
    modeMarker: "local",
    producedMode: "local",
    title: "本地翻译失败",
    source: "",
    body: localErrorBody,
    provenance: channelLabel("local"),
    sampleId: null,
  };
}
