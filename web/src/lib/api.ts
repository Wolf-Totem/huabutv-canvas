export class ApiError extends Error {
  status: number;
  code: number;
  reason: string;

  constructor(message: string, status: number, code: number, reason: string) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
    this.reason = reason;
  }
}

type Envelope<T> = {
  code: number;
  data: T;
  msg: string;
  reason?: string;
};

async function request<T>(url: string, init?: RequestInit): Promise<T> {
  const headers = new Headers(init?.headers);
  if (init?.body && !(init.body instanceof FormData) && !headers.has("Content-Type")) {
    headers.set("Content-Type", "application/json");
  }
  const resp = await fetch(url, {
    ...init,
    credentials: "include",
    headers,
  });
  let payload: Envelope<T> | null = null;
  try {
    payload = (await resp.json()) as Envelope<T>;
  } catch {
    if (!resp.ok) {
      throw new ApiError(`请求失败 (${resp.status})`, resp.status, resp.status, "http_error");
    }
    throw new ApiError("服务器返回了无效 JSON", resp.status, 50001, "invalid_response");
  }
  if (!resp.ok || !payload || payload.code !== 0) {
    throw new ApiError(
      payload?.msg || `请求失败 (${resp.status})`,
      resp.status,
      payload?.code ?? resp.status,
      payload?.reason || "api_error",
    );
  }
  return payload.data;
}

export const http = {
  get: <T>(url: string, init?: RequestInit) => request<T>(url, { ...init, method: "GET" }),
  post: <T>(url: string, body?: unknown, init?: RequestInit) =>
    request<T>(url, {
      ...init,
      method: "POST",
      body: body instanceof FormData ? body : body !== undefined ? JSON.stringify(body) : undefined,
    }),
  put: <T>(url: string, body?: unknown, init?: RequestInit) =>
    request<T>(url, {
      ...init,
      method: "PUT",
      body: body !== undefined ? JSON.stringify(body) : undefined,
    }),
  patch: <T>(url: string, body?: unknown, init?: RequestInit) =>
    request<T>(url, {
      ...init,
      method: "PATCH",
      body: body !== undefined ? JSON.stringify(body) : undefined,
    }),
  delete: <T>(url: string, init?: RequestInit) => request<T>(url, { ...init, method: "DELETE" }),
};
