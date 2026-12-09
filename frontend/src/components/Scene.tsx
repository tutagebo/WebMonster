import { ASSETS, Creature } from "../Creature";
import type { Gene } from "../types";

export function Scene({
  gene,
  reaction = "",
  sleep = false,
  label = "OBSERVATION ROOM",
}: {
  gene: Gene;
  reaction?: string;
  sleep?: boolean;
  label?: string;
}) {
  return (
    <div
      className="scene"
      style={{ backgroundImage: `url(${ASSETS}/backgrounds/laboratory.png)` }}
    >
      <div className="scene-label">
        <span className="live-light" />
        {label}
      </div>
      <div className="scene-subtitle">MICHICA RESEARCH INSTITUTE</div>
      <div className="specimen">
        <span className="specimen-shadow" />
        <Creature gene={gene} reaction={reaction} sleep={sleep} />
      </div>
      <div className="scene-corner">
        {gene.hatched ? "UNKNOWN LIFE" : "INCUBATION"} ·{" "}
        {String(gene.seed).slice(-6)}
      </div>
    </div>
  );
}
