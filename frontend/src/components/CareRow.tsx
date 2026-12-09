import { Icon } from "../Creature";
import { formatDate } from "../lib/formatDate";
import type { Care } from "../types";

export function CareRow({ care }: { care: Care }) {
  return (
    <article className="care-record">
      <Icon
        name={
          care.animation === "unknown"
            ? "flask"
            : care.animation === "workout"
              ? "dumbbell"
              : care.animation === "eat"
                ? "fruit"
                : care.animation === "surprise"
                  ? "surprise"
                  : "hand"
        }
      />
      <div>
        <strong>{care.name}</strong>
        <p>{care.reaction}</p>
      </div>
      <time dateTime={care.at}>{formatDate(care.at)}</time>
    </article>
  );
}
