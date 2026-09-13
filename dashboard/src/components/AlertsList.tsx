import type { Alert } from "../types";

interface Props {
  alerts: Alert[];
  emptyMessage?: string;
}

const TYPE_LABEL: Record<Alert["type"], string> = {
  price_drop: "Price drop",
  all_time_low: "All-time low",
  back_in_stock: "Back in stock",
  deal_score: "Deal score",
};

export function AlertsList({ alerts, emptyMessage = "No alerts yet." }: Props) {
  if (alerts.length === 0) {
    return <p className="empty-state">{emptyMessage}</p>;
  }

  return (
    <ul className="alerts-list">
      {alerts.map((a) => (
        <li key={a.id} className={`alert-item alert-${a.type}`}>
          <span className="alert-type-tag">{TYPE_LABEL[a.type]}</span>
          <span className="alert-message">{a.message}</span>
          <span className="alert-date">{new Date(a.created_at).toLocaleString()}</span>
        </li>
      ))}
    </ul>
  );
}
