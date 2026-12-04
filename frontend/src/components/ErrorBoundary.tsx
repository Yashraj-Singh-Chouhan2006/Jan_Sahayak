"use client";

import React from "react";

interface ErrorBoundaryState {
  hasError: boolean;
  message: string;
}

export class ErrorBoundary extends React.Component<
  { children: React.ReactNode },
  ErrorBoundaryState
> {
  constructor(props: { children: React.ReactNode }) {
    super(props);
    this.state = { hasError: false, message: "" };
  }

  static getDerivedStateFromError(error: Error): ErrorBoundaryState {
    return {
      hasError: true,
      message: error?.message || "Unexpected rendering error",
    };
  }

  render() {
    if (this.state.hasError) {
      return (
        <main style={{ minHeight: "100vh", display: "grid", placeItems: "center", background: "#FDF8EE", padding: 24, fontFamily: "system-ui, sans-serif" }}>
          <div style={{ maxWidth: 460, width: "100%", background: "#FFFDF9", border: "1.5px solid #E7D5BE", borderRadius: 16, padding: 20, color: "#4A2C12" }}>
            <h2 style={{ margin: "0 0 8px", fontSize: "1.1rem" }}>JanSahayak encountered a display error</h2>
            <p style={{ margin: "0 0 14px", fontSize: "0.86rem", color: "#755336" }}>
              {this.state.message}
            </p>
            <div style={{ display: "flex", gap: 8 }}>
              <button
                type="button"
                onClick={() => this.setState({ hasError: false, message: "" })}
                style={{ padding: "8px 14px", borderRadius: 999, border: "none", background: "#DF5F37", color: "#fff", fontWeight: 700, cursor: "pointer" }}
              >
                Retry View
              </button>
              <button
                type="button"
                onClick={() => window.location.reload()}
                style={{ padding: "8px 14px", borderRadius: 999, border: "1px solid #C8AE90", background: "#fff", color: "#4A2C12", fontWeight: 700, cursor: "pointer" }}
              >
                Reload App
              </button>
            </div>
          </div>
        </main>
      );
    }
    return this.props.children;
  }
}
