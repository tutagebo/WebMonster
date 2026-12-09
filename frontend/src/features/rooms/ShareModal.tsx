import { useState } from "react";
import { Modal } from "../../components/Modal";
import { Creature, Icon } from "../../Creature";
import type { Room } from "../../types";

export function ShareModal({ room, close }: { room: Room; close: () => void }) {
  const [message, setMessage] = useState("");
  const url = `${location.origin}/rooms/${room.id}`;
  const text = `「${room.creatureName}」をいっしょに育てよう。未来の姿は、まだ誰も知らない。 #MICHICA`;
  return (
    <Modal title="研究室の合鍵をわけよう" close={close}>
      <div className="share-preview">
        <Creature gene={room.gene} still />
        <p>
          {room.creatureName}
          <small>{room.name}</small>
        </p>
      </div>
      <p>
        登録なしで参加できます。
        <br />
        このURLを、友だちやコミュニティに。
      </p>
      <label className="form-label">
        研究室のURL
        <input readOnly value={url} onFocus={(e) => e.target.select()} />
      </label>
      <div className="form-actions">
        <button
          className="button primary"
          onClick={async () => {
            try {
              await navigator.clipboard.writeText(url);
              setMessage("URLをコピーしました。");
            } catch {
              setMessage("URLを選択してコピーしてください。");
            }
          }}
        >
          <Icon name="share" />
          URLをコピー
        </button>
        {!!navigator.share && (
          <button
            className="button"
            onClick={async () => {
              try {
                await navigator.share({ title: room.name, text, url });
                setMessage("共有しました。");
              } catch (e) {
                if ((e as Error).name !== "AbortError")
                  setMessage(
                    "この端末では共有を開けませんでした。URLをコピーしてください。",
                  );
              }
            }}
          >
            端末で共有
          </button>
        )}
      </div>
      <a
        className="download-link"
        href={`/og/${room.id}.png`}
        download={`${room.id}.png`}
      >
        いまの姿の共有画像を保存
      </a>
      <p className="share-message">{text}</p>
      <p role="status">{message}</p>
    </Modal>
  );
}
