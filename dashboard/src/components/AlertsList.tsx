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

// Bands, not a gradient: the model's score is a rough judgment, so three
// coarse buckets read more honestly than implying 73 vs 76 is meaningful.
function dealScoreBand(score: number): string {
  if (score >= 70) return "deal-score-strong";
  if (score >= 40) return "deal-score-moderate";
  return "deal-score-weak";
}

export function AlertsList({ alerts, emptyMessage = "No alerts yet." }: Props) {
  if (alerts.length === 0) {
    return <p className="empty-state">{emptyMessage}</p>;
  }

  return (
    <ul className="alerts-list">
      {alerts.map((a) => (
        <li key={a.id} className={`alert-item alert-${a.type}`}>
          <span className="alert-type-tag">{TYPE_LABEL[a.type]}</span>
          {a.deal_score != null && (
            <span className={`deal-score-badge ${dealScoreBand(a.deal_score)}`}>
              {a.deal_score}
              <span className="deal-score-max">/100</span>
            </span>
          )}
          <span className="alert-message">{a.message}</span>
          <span className="alert-date">{new Date(a.created_at).toLocaleString()}</span>
        </li>
      ))}
    </ul>
  );
}
