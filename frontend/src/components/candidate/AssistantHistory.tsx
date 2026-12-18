import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { FileSearch, History, Sparkles, Trash2 } from "lucide-react";
import { useTranslation } from "react-i18next";
import { assistantRepository, type HistoryResult } from "../../api/http/HttpAssistantRepository";
import { useAuth } from "../../app/authContext";
import { Button } from "../ui/Button";
import { useToast } from "../ui/useToast";

/** Past assistant answers; opening one shows it again without spending a request. */
export function AssistantHistory({ onOpen }: { onOpen: (item: HistoryResult) => void }) {
  const { t, i18n } = useTranslation();
  const { session } = useAuth();
  const client = useQueryClient();
  const toast = useToast();
  const history = useQuery({ queryKey: ["assistant-history"], queryFn: () => assistantRepository.history() });
  const open = useMutation({
    mutationFn: (id: string) => assistantRepository.historyItem(id),
    onSuccess: onOpen,
    onError: () => toast.showToast({ tone: "error", title: t("assistant.history.openError") }),
  });
  const remove = useMutation({
    mutationFn: (id: string) => assistantRepository.deleteHistory(id, session!.csrfToken),
    onSuccess: () => void client.invalidateQueries({ queryKey: ["assistant-history"] }),
    onError: () => toast.showToast({ tone: "error", title: t("assistant.history.deleteError") }),
  });
  const items = history.data ?? [];
  if (!items.length) return null;
  const date = new Intl.DateTimeFormat(i18n.language.startsWith("kk") ? "kk-KZ" : "ru-RU", { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" });

  return (
    <section className="assistant-card assistant-history">
      <h2><History size={18} aria-hidden="true" /> {t("assistant.history.title")}</h2>
      <ul>
        {items.map((item) => (
          <li key={item.id}>
            <span className="assistant-history__icon" aria-hidden="true">{item.kind === "resume" ? <FileSearch size={16} /> : <Sparkles size={16} />}</span>
            <div className="assistant-history__text">
              <span className="assistant-history__meta">
                {t(`assistant.history.kinds.${item.kind}`)} · {date.format(new Date(item.createdAt))}
                {item.score !== undefined ? ` · ${item.score}/100` : ""}
              </span>
              <p>{item.title}</p>
              {item.instruction ? <p className="assistant-history__instruction">«{item.instruction}»</p> : null}
            </div>
            <div className="assistant-history__actions">
              <Button size="sm" variant="secondary" isLoading={open.isPending && open.variables === item.id} onClick={() => open.mutate(item.id)}>
                {t("assistant.history.open")}
              </Button>
              <Button size="sm" variant="quiet" aria-label={t("assistant.history.delete")} disabled={remove.isPending} onClick={() => remove.mutate(item.id)}>
                <Trash2 size={16} aria-hidden="true" />
              </Button>
            </div>
          </li>
        ))}
      </ul>
    </section>
  );
}
