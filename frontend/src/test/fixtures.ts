import type { Care, Evolution, Gene, Room, Session } from "../types";

export const gene: Gene = {
  schema: 1, seed: 42, assetVersion: 1, rendererVersion: 1,
  hatched: false, egg: 1, body: 1, size: 2, palette: 0,
  eyes: 1, eyeCount: 2, mouth: 1, arms: 1, legs: 1, ears: 0,
  horns: 0, wings: 0, tail: 0, tentacles: 0, pattern: 0, organ: 0,
  expression: 0, mutations: 0,
};
export const session: Session = {
  account: null, csrf: "test-csrf", appName: "MICHICA",
  serverTime: "2026-12-07T06:00:00+09:00", stockLimit: 4, recoveryHours: 4,
};
export function makeRoom(overrides: Partial<Room> = {}): Room {
  return {
    id: "observatory", name: "テスト研究室", creatureName: "テストの子",
    description: "みんなの研究室", official: true, owner: false, favorite: false,
    gene, total: 0, born: session.serverTime, ageDays: 0,
    observation: "小さな鼓動が聞こえる。", dormant: false,
    allowance: {
      remaining: 4, limit: 4, ready: true,
      nextAt: null,
    },
    offerId: "offer-one",
    choices: ["お肉をあげる", "なでる", "音楽を聴く", "不思議な薬"].map((name, i) => ({
      id: `action-${i}`, name, description: `選択肢${i}`, icon: "hand", animation: "pet",
    })),
    recent: [], serverTime: session.serverTime, ...overrides,
  };
}
export function careRecord(id = 1): Care {
  return { id, name: `お世話${id}`, reaction: "うれしそう。", animation: "pet", at: session.serverTime };
}
export function evolutionRecord(id = 1): Evolution {
  return {
    id, before: gene, after: { ...gene, hatched: true, mutations: 1 },
    description: `姿の変化${id}`, observation: "卵から出てきた。",
    total: 3, ageDays: 0, at: session.serverTime,
  };
}
export function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (error: Error) => void;
  const promise = new Promise<T>((ok, fail) => { resolve = ok; reject = fail; });
  return { promise, resolve, reject };
}
