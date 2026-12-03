import { Link } from "../lib/router";

export function Soon({ label }: { label: string | null }) {
  return (
    <div className="soon-page">
      <div className="state">
        <strong>{label ? `${label} is coming soon` : "Page not found"}</strong>
        <span>{label ? "This view arrives in a later phase." : "There is nothing at this address."}</span>
        <Link to="/" className="btn btn-ghost edge-light">
          Back to Dashboard
        </Link>
      </div>
    </div>
  );
}
