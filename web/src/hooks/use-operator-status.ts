"use client";

import { useEffect, useState } from "react";
import { operatorApi } from "@/lib/operator-api";
import { auth } from "@/lib/auth";

type OperatorStatus = "checking" | "signed-in" | "initialized" | "needs-setup" | "unavailable";

export function useOperatorStatus() {
  const [status, setStatus] = useState<OperatorStatus>("checking");
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    const token = auth.getToken();
    if (token) {
      auth.setToken(token);
      setStatus("signed-in");
      return;
    }

    const controller = new AbortController();
    const timeout = setTimeout(() => controller.abort(), 8000);
    let active = true;
    void operatorApi
      .authStatus(controller.signal)
      .then(({ initialized }) => {
        if (active) setStatus(initialized ? "initialized" : "needs-setup");
      })
      .catch(() => {
        if (active) setStatus("unavailable");
      })
      .finally(() => clearTimeout(timeout));

    return () => {
      active = false;
      clearTimeout(timeout);
      controller.abort();
    };
  }, [attempt]);

  function retry() {
    setStatus("checking");
    setAttempt((previous) => previous + 1);
  }

  return { status, retry };
}
