import { act, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter } from "react-router-dom";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { App } from "./App";
import { api, setCSRF } from "./api";
import { careRecord, deferred, evolutionRecord, makeRoom, session } from "./test/fixtures";

vi.mock("./api", () => ({ api: vi.fn(), setCSRF: vi.fn() }));
// Canvas描画は実素材を用いるGo側の合成試験で確認し、ここでは画面操作を検証する。
vi.mock("./Creature", () => ({
  ASSETS: "/assets/pixel-art/v1",
  Creature: () => <div role="img" aria-label="生命体" />,
  Icon: () => <span aria-hidden="true" />,
}));
const apiMock = vi.mocked(api);
type Responder = (path: string, method?: string, body?: unknown) => unknown;
function respond(handler: Responder) {
  apiMock.mockImplementation((async (path, method, body) => {
    if (path === "session") return session;
    return handler(path, method, body);
  }) as typeof api);
}
function open(path = "/rooms/observatory") {
  const user = userEvent.setup();
  render(<MemoryRouter initialEntries={[path]}><App /></MemoryRouter>);
  return user;
}
beforeEach(() => {
  apiMock.mockReset();
});

describe("接続とお世話", () => {
  it("初期接続に失敗した後、再試行でセッションと画面を復旧する", async () => {
    respond(() => makeRoom());
    apiMock.mockRejectedValueOnce(new Error("接続できません"));
    const user = open();
    expect(await screen.findByRole("alert")).toHaveTextContent("接続できません");
    await user.click(screen.getByRole("button", { name: "もう一度接続する" }));
    expect(await screen.findByRole("heading", { name: "テスト研究室" })).toBeInTheDocument();
    expect(setCSRF).toHaveBeenCalledWith("test-csrf");
    expect(screen.getByText("ストックは満タンです")).toBeInTheDocument();
    expect(screen.queryByLabelText(/次の1回分まで/)).not.toBeInTheDocument();
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });

  it("4択から1件だけ送信し、送信中は全選択肢を無効にし、残りがあればすぐ続けられる", async () => {
    const pending = deferred<unknown>();
    const ready = makeRoom();
    let current = ready;
    respond((path) => path.endsWith("/care") ? pending.promise : current);
    const user = open();
    const choice = await screen.findByRole("button", { name: /お肉をあげる/ });
    await user.dblClick(choice);
    for (const action of ready.choices) {
      expect(screen.getByRole("button", { name: new RegExp(action.name) })).toBeDisabled();
    }
    const careCalls = () => apiMock.mock.calls.filter(([path]) => path.endsWith("/care"));
    expect(careCalls()).toEqual([["rooms/observatory/care", "POST", { offerId: "offer-one", actionId: "action-0" }]]);
    current = makeRoom({
      total: 1, recent: [careRecord()],
      allowance: { ...ready.allowance, ready: true, remaining: 3, nextAt: "2026-12-07T10:00:00+09:00" },
    });
    await act(async () => pending.resolve({ reaction: "気持ちよさそう。", animation: "pet", mutation: "", share: false }));
    expect(screen.getByText("気持ちよさそう。")).toBeInTheDocument();
    expect(screen.getByLabelText("お世話ストック残り3回")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /お肉をあげる/ })).toBeEnabled();
    expect(careCalls()).toHaveLength(1);
  });

  it("別タブで消費済みの409エラーでも再取得した休憩状態とエラーを表示する", async () => {
    let current = makeRoom();
    respond((path) => {
      if (path.endsWith("/care")) {
        current = makeRoom({ choices: [], allowance: {
          ...current.allowance, ready: false, remaining: 0, nextAt: "2026-12-07T10:00:00+09:00",
        } });
        throw new Error("この選択肢は使用済みです。");
      }
      return current;
    });
    const user = open();
    await user.click(await screen.findByRole("button", { name: /なでる/ }));
    expect(await screen.findByRole("alert")).toHaveTextContent("この選択肢は使用済みです。");
    expect(await screen.findByText("ストックを回復しています")).toBeInTheDocument();
  });

  it("ストックが0なら4択を隠し次の1回分のタイマーを表示する", async () => {
    const ready = makeRoom();
    respond(() => makeRoom({ choices: [], allowance: {
      ...ready.allowance, remaining: 0, ready: false,
      nextAt: "2026-12-07T10:00:00+09:00",
    } }));
    open();
    expect(await screen.findByText("ストックを回復しています")).toBeInTheDocument();
    expect(screen.getByLabelText("お世話ストック残り0回")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /なでる/ })).not.toBeInTheDocument();
  });

  it("初回は4回続けてお世話でき、毎回新しい選択肢と反応を表示する", async () => {
    let current = makeRoom();
    respond((path) => {
      if (!path.endsWith("/care")) return current;
      const used = current.total + 1;
      current = makeRoom({ offerId: `offer-${used + 1}`, total: used,
        choices: used === 4 ? [] : makeRoom().choices,
        allowance: { ...current.allowance, remaining: 4-used, ready: used < 4,
          nextAt: "2026-12-07T10:00:00+09:00",
        },
      });
      return { reaction: `反応${used}`, animation: "pet", mutation: "", share: false };
    });
    const user = open();
    expect(await screen.findByLabelText("お世話ストック残り4回")).toBeInTheDocument();
    for (let used = 1; used <= 4; used++) {
      await user.click(await screen.findByRole("button", { name: /お肉をあげる/ }));
      expect(await screen.findByText(`反応${used}`)).toBeInTheDocument();
      expect(screen.getByLabelText(`お世話ストック残り${4-used}回`)).toBeInTheDocument();
      if (used < 4) {
        expect(screen.getByRole("button", { name: /お肉をあげる/ })).toBeEnabled();
      }
    }
    expect(screen.getByText("ストックを回復しています")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /お肉をあげる/ })).not.toBeInTheDocument();
    expect(apiMock.mock.calls.filter(([path]) => path.endsWith("/care")).map(([, , body]) => body)).toEqual(
      ["offer-one", "offer-2", "offer-3", "offer-4"].map((offerId) => ({ offerId, actionId: "action-0" })),
    );
  });

  it.each([0, 1])("残り%i回でも回復時刻に自動更新し、端末時計のずれを補正する", async (remaining) => {
    vi.useFakeTimers({ toFake: ["Date", "setInterval", "clearInterval"] });
    const clientStart = new Date("2030-01-01T00:00:00Z").getTime();
    vi.setSystemTime(clientStart);
    let current = makeRoom({ choices: remaining ? makeRoom().choices : [],
      allowance: { remaining, ready: remaining > 0, limit: 4, nextAt: "2026-12-07T10:00:00+09:00" },
    });
    respond(() => current);
    try {
      await act(async () => { render(<MemoryRouter initialEntries={["/rooms/observatory"]}><App /></MemoryRouter>); });
      expect(screen.getByLabelText("次の1回分まで04時間00分00秒")).toHaveTextContent("04:00:00");
      expect(screen.getByLabelText(`お世話ストック残り${remaining}回`)).toBeInTheDocument();
      current = makeRoom({ serverTime: "2026-12-07T10:00:00+09:00",
        allowance: { remaining: remaining + 1, ready: true, limit: 4, nextAt: "2026-12-07T14:00:00+09:00" },
      });
      vi.setSystemTime(clientStart + 4 * 3600000 - 1000);
      await act(async () => { await vi.advanceTimersByTimeAsync(1000); });
      expect(screen.getByLabelText(`お世話ストック残り${remaining + 1}回`)).toBeInTheDocument();
      expect(screen.getByRole("button", { name: /お肉をあげる/ })).toBeEnabled();
      expect(screen.getByLabelText("次の1回分まで04時間00分00秒")).toBeInTheDocument();
      expect(apiMock.mock.calls.filter(([path]) => path === "rooms/observatory")).toHaveLength(2);
    } finally {
      vi.useRealTimers();
    }
  });

  it("匿名のお気に入り操作にはログイン案内を表示する", async () => {
    respond(() => makeRoom());
    const user = open();
    await user.click(await screen.findByRole("button", { name: "お気に入りに保存" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("ログインが必要");
    expect(apiMock.mock.calls.some(([path]) => path.endsWith("/favorite"))).toBe(false);
  });

  it("存在しない研究室では取得エラーを表示する", async () => {
    respond(() => { throw new Error("研究室が見つかりません。"); });
    open("/rooms/missing");
    expect(await screen.findByRole("alert")).toHaveTextContent("研究室が見つかりません。");
  });
});

describe("パスワードの入力ルール", () => {
  async function fillProfile(user: ReturnType<typeof userEvent.setup>, mode: string) {
    await user.type(await screen.findByLabelText(/^メールアドレス/), "researcher@example.test");
    if (mode === "register") {
      await user.type(screen.getByLabelText(/^研究員の名前/), "テスト研究員");
      await user.click(screen.getByRole("checkbox"));
    }
  }

  it.each(["register", "login"])("%s画面で空白・全角文字・9文字以下を送信しない", async (mode) => {
    respond(() => ({ ok: true }));
    const user = open(`/${mode}`);
    await fillProfile(user, mode);
    const password = screen.getByLabelText(/^パスワード/);
    expect(password).toHaveAccessibleDescription("10〜72文字の半角英数字・記号（空白は使えません）");
    expect(password).toHaveAttribute("maxLength", "72");
    const submit = screen.getByRole("button", { name: mode === "register" ? "研究員として登録する" : "ログインする" });
    for (const value of ["Password 12", "ＡＢＣ１２３ａｂｃｄ", "研究員Password12", "Abcdef123", "Password12🙂"]) {
      await user.clear(password);
      await user.type(password, value);
      expect(password).toBeInvalid();
      await user.click(submit);
      expect(apiMock.mock.calls.some(([path]) => path === mode)).toBe(false);
    }
  });

  it.each(["register", "login"])("%s画面で半角英数字と全32種の半角記号をそのまま送信して手帳へ移る", async (mode) => {
    let authenticated = false;
    apiMock.mockImplementation((async (path) => {
      if (path === "session") return { ...session, account: authenticated ? { name: "テスト研究員", email: "researcher@example.test" } : null };
      if (path === mode) { authenticated = true; return { ok: true }; }
      if (path === "me") return [];
      throw new Error(`Unexpected request: ${path}`);
    }) as typeof api);
    const user = open(`/${mode}`);
    await fillProfile(user, mode);
    const password = screen.getByLabelText(/^パスワード/);
    const value = "Research2026!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~";
    await user.click(password);
    await user.paste(value);
    expect(password).toBeValid();
    await user.click(screen.getByRole("button", { name: mode === "register" ? "研究員として登録する" : "ログインする" }));
    await waitFor(() => expect(apiMock).toHaveBeenCalledWith(mode, "POST", {
      email: "researcher@example.test", password: value, name: mode === "register" ? "テスト研究員" : "",
    }));
    await waitFor(() => expect(apiMock).toHaveBeenCalledWith("me"));
    expect(screen.queryByRole("button", { name: "ログインする" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "研究員として登録する" })).not.toBeInTheDocument();
  });
});

describe("履歴の表示と競合", () => {
  it("進化→お世話→進化の切り替えで異なる型の履歴を混ぜない", async () => {
    respond((path) => path.includes("/history")
      ? { items: path.includes("kind=care") ? [careRecord()] : [evolutionRecord()], next: 0 }
      : makeRoom());
    const user = open("/rooms/observatory/history");
    expect(await screen.findByRole("heading", { name: "姿の変化1" })).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "みんなのお世話" }));
    expect(await screen.findByText("お世話1")).toBeInTheDocument();
    expect(screen.queryByText("姿の変化1")).not.toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "姿の変化" }));
    expect(await screen.findByRole("heading", { name: "姿の変化1" })).toBeInTheDocument();
    expect(screen.queryByText("お世話1")).not.toBeInTheDocument();
  });

  it("選択中のタブをもう一度押しても表示済み履歴を消さない", async () => {
    respond((path) => path.includes("/history") ? { items: [evolutionRecord()], next: 0 } : makeRoom());
    const user = open("/rooms/observatory/history");
    await screen.findByRole("heading", { name: "姿の変化1" });
    await user.click(screen.getByRole("button", { name: "姿の変化" }));
    expect(screen.getByRole("heading", { name: "姿の変化1" })).toBeInTheDocument();
  });

  it("タブ切り替え前の遅い応答で現在の履歴を上書きしない", async () => {
    const old = deferred<unknown>();
    respond((path) => {
      if (path.includes("kind=evolution")) return old.promise;
      if (path.includes("kind=care")) return { items: [careRecord()], next: 0 };
      return makeRoom();
    });
    const user = open("/rooms/observatory/history");
    await user.click(await screen.findByRole("button", { name: "みんなのお世話" }));
    await screen.findByText("お世話1");
    await act(async () => old.resolve({ items: [evolutionRecord()], next: 99 }));
    expect(screen.getByText("お世話1")).toBeInTheDocument();
    expect(screen.queryByText("姿の変化1")).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "もっと前の記録を読む" })).not.toBeInTheDocument();
  });

  it("古いリクエストの失敗を現在のタブに表示しない", async () => {
    const old = deferred<unknown>();
    respond((path) => path.includes("kind=evolution") ? old.promise
      : path.includes("kind=care") ? { items: [careRecord()], next: 0 } : makeRoom());
    const user = open("/rooms/observatory/history");
    await user.click(await screen.findByRole("button", { name: "みんなのお世話" }));
    await screen.findByText("お世話1");
    await act(async () => old.reject(new Error("古い通信のエラー")));
    expect(screen.queryByRole("alert")).not.toBeInTheDocument();
  });

  it("続きを取得するとカーソルを送り、古い履歴を末尾に追加する", async () => {
    respond((path) => {
      if (!path.includes("/history")) return makeRoom();
      return path.includes("before=20")
        ? { items: [evolutionRecord(19)], next: 0 }
        : { items: [evolutionRecord(20)], next: 20 };
    });
    const user = open("/rooms/observatory/history");
    await user.click(await screen.findByRole("button", { name: "もっと前の記録を読む" }));
    await screen.findByRole("heading", { name: "姿の変化19" });
    expect(screen.getAllByRole("heading", { level: 2 }).map((h) => h.textContent)).toEqual(["姿の変化20", "姿の変化19"]);
    expect(apiMock).toHaveBeenCalledWith("rooms/observatory/history?kind=evolution&before=20");
    await waitFor(() => expect(screen.queryByRole("button", { name: "もっと前の記録を読む" })).not.toBeInTheDocument());
  });
});
