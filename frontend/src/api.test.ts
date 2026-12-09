import { beforeEach, describe, expect, it, vi } from "vitest";
import { api, APIError, setCSRF } from "./api";

const fetchMock = vi.fn<typeof fetch>();
beforeEach(() => {
  vi.stubGlobal("fetch", fetchMock);
  setCSRF("");
});
function reply(body: unknown, status = 200) {
  fetchMock.mockResolvedValueOnce(new Response(JSON.stringify(body), {
    status, headers: { "Content-Type": "application/json" },
  }));
}
describe("API通信", () => {
  it("GETは同一オリジンのCookieを使って取得する", async () => {
    reply({ total: 3 });
    await expect(api("rooms/observatory")).resolves.toEqual({ total: 3 });
    expect(fetchMock).toHaveBeenCalledWith("/api/rooms/observatory", {
      method: "GET", credentials: "same-origin", headers: {}, body: undefined,
    });
  });
  it.each(["POST", "PATCH", "DELETE"])("%sはJSONと最新のCSRFを送る", async (method) => {
    setCSRF("old");
    setCSRF("rotated");
    reply({ ok: true });
    await api("rooms/id", method, { name: "研究室" });
    expect(fetchMock).toHaveBeenCalledWith("/api/rooms/id", expect.objectContaining({
      method, headers: { "Content-Type": "application/json", "X-CSRF-Token": "rotated" },
      body: JSON.stringify({ name: "研究室" }),
    }));
  });
  it.each([400, 401, 403, 409, 429, 500])("HTTP %iの理由とステータスを保持する", async (status) => {
    reply({ error: "テスト用エラー" }, status);
    await expect(api("session")).rejects.toMatchObject({ message: "テスト用エラー", status });
  });
  it("エラー本文がない場合もAPIErrorを返す", async () => {
    reply({}, 503);
    const error = await api("session").catch((e: unknown) => e);
    expect(error).toBeInstanceOf(APIError);
    expect(error).toMatchObject({ status: 503, message: "通信に失敗しました。" });
  });
  it("プロキシがHTMLエラーを返しても日本語のエラーを返す", async () => {
    fetchMock.mockResolvedValueOnce(new Response("<html>Bad Gateway</html>", { status: 502 }));
    await expect(api("session")).rejects.toMatchObject({ status: 502, message: "研究室との通信に失敗しました。" });
  });
  it("ネットワーク障害を成功扱いしない", async () => {
    fetchMock.mockRejectedValueOnce(new TypeError("Failed to fetch"));
    await expect(api("session")).rejects.toThrow("Failed to fetch");
  });
});
