export function SessionEnded() {
  return (
    <div className="fullscreen">
      <div className="surface-card panel" role="alert">
        <h1>Session ended</h1>
        <p>
          Run <code>vpswatch open &lt;host&gt;</code> again to start a new session.
        </p>
      </div>
    </div>
  );
}
