import { Icon } from "../Creature";

export function Loading() {
  return (
    <div className="loading">
      <Icon name="egg" />
      <p>研究室に接続しています…</p>
    </div>
  );
}
