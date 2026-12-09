import { useEffect, useRef, useState } from "react";
import type { Gene } from "./types";
export const ASSETS = "/assets/pixel-art/v1";
type Manifest = {
  baseColors: string[];
  palettes: { name: string; colors: string[] }[];
  layers: string[];
  bodies: Record<
    string,
    {
      anchors: Record<string, [number, number]>;
      eyes: Record<string, [number, number][]>;
    }
  >;
};
const images = new Map<string, Promise<HTMLImageElement>>();
let manifest: Promise<Manifest> | undefined;
function load(path: string) {
  let promise = images.get(path);
  if (!promise) {
    promise = new Promise<HTMLImageElement>((resolve, reject) => {
      const im = new Image();
      im.onload = () => resolve(im);
      im.onerror = () => reject(new Error("素材を読み込めませんでした。"));
      im.src = ASSETS + "/" + path;
    });
    images.set(path, promise);
  }
  return promise;
}
function rgb(h: string) {
  return [
    parseInt(h.slice(1, 3), 16),
    parseInt(h.slice(3, 5), 16),
    parseInt(h.slice(5, 7), 16),
  ];
}
export async function renderCreature(
  g: Gene,
  blink = false,
): Promise<HTMLCanvasElement> {
  if (g.assetVersion !== 1 || g.rendererVersion !== 1)
    throw new Error("この姿の描画形式には対応していません。");
  manifest ??= fetch(ASSETS + "/manifests/parts.json").then((r) => r.json());
  const m = await manifest;
  const out = document.createElement("canvas");
  out.width = out.height = 128;
  const ctx = out.getContext("2d")!;
  ctx.imageSmoothingEnabled = false;
  const base = m.baseColors.map(rgb),
    palette = m.palettes[g.palette].colors.map(rgb);
  async function part(kind: string, id: number) {
    const image = await load(`creatures/${kind}/${id}.png`);
    const c = document.createElement("canvas");
    c.width = c.height = 64;
    const cx = c.getContext("2d")!;
    cx.drawImage(image, 0, 0);
    const pixels = cx.getImageData(0, 0, 64, 64);
    for (let n = 0; n < pixels.data.length; n += 4) {
      const i = base.findIndex((v) =>
        v.every((x, j) => x === pixels.data[n + j]),
      );
      if (i >= 0) palette[i].forEach((x, j) => (pixels.data[n + j] = x));
    }
    cx.putImageData(pixels, 0, 0);
    return c;
  }
  if (!g.hatched) {
    ctx.drawImage(await part("eggs", g.egg), 32, 28);
    return out;
  }
  const ids: Record<string, number> = {
    bodies: g.body,
    eyes: g.eyes,
    mouths: g.mouth,
    arms: g.arms,
    legs: g.legs,
    ears: g.ears,
    horns: g.horns,
    wings: g.wings,
    tails: g.tail,
    tentacles: g.tentacles,
    patterns: g.pattern,
    organs: g.organ,
  };
  const b = m.bodies[String(g.body)];
  const rendered = await Promise.all(
    m.layers.map(async (kind) => ({
      kind,
      canvas: ids[kind] ? await part(kind, ids[kind]) : null,
    })),
  );
  const body = rendered.find((v) => v.kind === "bodies")!.canvas!;
  for (const { kind, canvas } of rendered) {
    if (!canvas) continue;
    if (kind === "patterns") {
      const pc = canvas.getContext("2d")!;
      pc.globalCompositeOperation = "destination-in";
      pc.drawImage(body, 0, 0);
      pc.globalCompositeOperation = "source-over";
    }
    const positions =
      kind === "eyes" ? b.eyes[String(g.eyeCount)] : [b.anchors[kind]];
    for (const [x, y] of positions) {
      if (kind === "eyes" && blink) {
        ctx.fillStyle = m.palettes[g.palette].colors[0];
        ctx.fillRect(x + 29, y + 28, 7, 2);
      } else ctx.drawImage(canvas, x, y - 4);
    }
  }
  if (g.size !== 2) {
    const c = document.createElement("canvas");
    c.width = c.height = 128;
    const cx = c.getContext("2d")!;
    cx.imageSmoothingEnabled = false;
    const size = g.size === 1 ? 112 : 140;
    cx.drawImage(out, (128 - size) / 2, (128 - size) / 2, size, size);
    return c;
  }
  return out;
}
export function Creature({
  gene,
  reaction = "",
  sleep = false,
  still = false,
  className = "",
}: {
  gene: Gene;
  reaction?: string;
  sleep?: boolean;
  still?: boolean;
  className?: string;
}) {
  const ref = useRef<HTMLCanvasElement>(null);
  const [error, setError] = useState("");
  useEffect(() => {
    let cancelled = false;
    let timer: ReturnType<typeof setTimeout>;
    const paint = async (blink = false) => {
      try {
        const im = await renderCreature(gene, blink);
        if (cancelled) return;
        const cx = ref.current?.getContext("2d");
        cx?.clearRect(0, 0, 128, 128);
        cx?.drawImage(im, 0, 0);
        setError("");
      } catch (e) {
        setError((e as Error).message);
      }
    };
    void paint(sleep);
    if (!still && !sleep) {
      const tick = async () => {
        await paint(true);
        timer = setTimeout(() => {
          void paint();
          timer = setTimeout(tick, 4200);
        }, 140);
      };
      timer = setTimeout(tick, 4200);
    }
    return () => {
      cancelled = true;
      clearTimeout(timer);
    };
  }, [JSON.stringify(gene), sleep, still]);
  return (
    <div
      className={`creature ${still ? "still" : ""} ${sleep ? "sleep" : ""} reaction-${reaction} ${className}`}
    >
      <canvas
        ref={ref}
        width={128}
        height={128}
        role="img"
        aria-label={
          gene.hatched ? "いまの生命体の姿" : "小さな模様のある未知の卵"
        }
      />
      {error && <span role="alert">{error}</span>}
    </div>
  );
}
export function Icon({
  name,
  className = "",
}: {
  name: string;
  className?: string;
}) {
  return (
    <img
      className={"pixel-icon " + className}
      src={`${ASSETS}/actions/${name}.png`}
      alt=""
      aria-hidden="true"
    />
  );
}
