export type Gene = {
  schema: number;
  seed: number;
  assetVersion: number;
  rendererVersion: number;
  hatched: boolean;
  egg: number;
  body: number;
  size: number;
  palette: number;
  eyes: number;
  eyeCount: number;
  mouth: number;
  arms: number;
  legs: number;
  ears: number;
  horns: number;
  wings: number;
  tail: number;
  tentacles: number;
  pattern: number;
  organ: number;
  expression: number;
  mutations: number;
};
export type Action = {
  id: string;
  name: string;
  description: string;
  icon: string;
  animation: string;
};
export type Care = {
  id: number;
  name: string;
  reaction: string;
  animation: string;
  at: string;
};
export type Evolution = {
  id: number;
  before: Gene;
  after: Gene;
  description: string;
  observation: string;
  total: number;
  ageDays: number;
  at: string;
};
export type Room = {
  id: string;
  name: string;
  creatureName: string;
  description: string;
  official: boolean;
  owner: boolean;
  favorite: boolean;
  gene: Gene;
  total: number;
  born: string;
  ageDays: number;
  observation: string;
  dormant: boolean;
  allowance: {
    remaining: number;
    limit: number;
    ready: boolean;
    nextAt: string | null;
  };
  offerId: string;
  choices: Action[];
  recent: Care[];
  serverTime: string;
};
export type Session = {
  account: null | { name: string; email: string };
  csrf: string;
  appName: string;
  serverTime: string;
  stockLimit: number;
  recoveryHours: number;
};

export type MyRoom = {
  id: string;
  name: string;
  creatureName: string;
  gene: Gene;
  owner: boolean;
  total: number;
};
