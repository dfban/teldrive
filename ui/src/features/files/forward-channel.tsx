import { Button, Tooltip } from "@heroui/react";
import { useRef, useState } from "react";
import { createPortal } from "react-dom";
import type { FileEntry } from "../../api/types";

type Target = { ID: number; Name: string };
const endpoint = "/api/v1/forward-channel";

export function ForwardChannel({ files, pending }: { files: FileEntry[]; pending: boolean }) {
  const dialog = useRef<HTMLDialogElement>(null);
  const [targets, setTargets] = useState<Target[]>([]);
  const [target, setTarget] = useState("");
  const [status, setStatus] = useState("");
  const [busy, setBusy] = useState(false);
  const [finished, setFinished] = useState(false);
  const [batch, setBatch] = useState<FileEntry[]>([]);

  async function open() {
    setBatch([...files]);
    setTarget("");
    setTargets([]);
    setFinished(false);
    setBusy(true);
    setStatus("게시 가능한 채널을 찾고 있습니다…");
    dialog.current?.showModal();
    try {
      const res = await fetch(endpoint, { cache: "no-store" });
      if (!res.ok) throw new Error();
      const list: Target[] = (await res.json()) ?? [];
      setTargets(list);
      setStatus(list.length ? "" : "게시 권한이 있는 채널이 없습니다.");
    } catch {
      setStatus("채널 목록을 불러오지 못했습니다. 텔레그램 로그인 상태를 확인하세요.");
    } finally {
      setBusy(false);
    }
  }

  async function send() {
    if (!target || busy || finished) return;
    setBusy(true);
    try {
      setStatus(`파일 ${batch.length}개 전달 중…`);
      const res = await fetch(endpoint, {
        method: "POST",
        headers: { "Content-Type": "application/json", "X-Teldrive-Forward": "1" },
        body: JSON.stringify({ fileIds: batch.map(f => f.id), channelId: Number(target) }),
      });
      const result = await res.json().catch(() => null);
      if (!res.ok || !result?.total || result.sent !== result.total) {
        const count = result?.total ? ` (${result.sent}/${result.total}개 항목 완료)` : "";
        setStatus(`전달 중단${count}. 재시도 전에 채널과 전달 제한을 확인하세요.`);
        return;
      }
      setStatus(`${batch.length}개 파일 전달 완료`);
    } catch {
      setStatus("연결이 끊겼습니다. 재시도 전에 채널을 확인하세요.");
    } finally {
      setBusy(false);
      setFinished(true);
    }
  }

  return (
    <>
      <Tooltip delay={300}>
        <Button size="sm" variant="ghost" isDisabled={pending || busy} onPress={open}>
          <svg
            aria-hidden="true"
            width="16"
            height="16"
            viewBox="0 0 24 24"
            fill="none"
            stroke="currentColor"
            strokeWidth="1.8"
            strokeLinejoin="round"
          >
            <path d="M21 3 3 10l7 3 4 8 7-18ZM10 13 21 3" />
          </svg>
          채널로 전달
        </Button>
        <Tooltip.Content placement="top">채널로 전달</Tooltip.Content>
      </Tooltip>
      {createPortal(
        <dialog
          ref={dialog}
          aria-label="채널로 전달"
          onCancel={(e) => {
            if (busy) e.preventDefault();
          }}
          className="m-auto w-[min(92vw,420px)] rounded-2xl border border-border bg-surface p-6 text-foreground shadow-xl backdrop:bg-black/50"
        >
          <h2 className="text-lg font-semibold">채널로 전달 · 파일 {batch.length}개</h2>
          <ul className="my-3 max-h-28 overflow-auto text-sm">
            {batch.map((file) => (
              <li key={file.id} className="break-all">
                {file.name}
              </li>
            ))}
          </ul>
          <label className="text-sm">
            받는 텔레그램 채널
            <select
              className="mt-2 w-full rounded-lg border border-border bg-surface p-3"
              disabled={busy || finished}
              value={target}
              onChange={(e) => setTarget(e.target.value)}
            >
              <option value="">채널 선택</option>
              {targets.map((c) => (
                <option key={c.ID} value={c.ID}>
                  {c.Name} · {c.ID}
                </option>
              ))}
            </select>
          </label>
          <p className="mt-4 text-sm">
            최대 10개씩 묶어 보냅니다. 분할 파일은 조각마다 한 항목으로 계산합니다. 묶음에는 원본 전달 출처가 표시되지 않습니다.
          </p>
          {batch.some((f) => f.encryption) && (
            <p className="mt-2 text-sm font-semibold">
              암호화된 파일은 암호화 상태로 전달되어 바로 열 수 없습니다.
            </p>
          )}
          <p role="status" className="mt-3 break-all text-sm">
            {status}
          </p>
          <div className="mt-5 flex justify-end gap-2">
            <Button variant="ghost" isDisabled={busy} onPress={() => dialog.current?.close()}>
              닫기
            </Button>
            {!finished && (
              <Button isDisabled={busy || !target} onPress={send}>
                전달하기
              </Button>
            )}
          </div>
        </dialog>,
        document.body,
      )}
    </>
  );
}
