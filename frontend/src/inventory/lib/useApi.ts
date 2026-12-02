"use client";
/* eslint-disable react-hooks/set-state-in-effect -- منقول من نظام المخزن كما هو ويعمل؛ يُراجع عند إعادة كتابة الصفحة. */

import { useEffect, useState } from "react";

import { apiGet } from "./api";

type State<T> = { data: T | null; error: unknown; loading: boolean };

/** Fetch an API path and re-fetch whenever the path or its params change. */
export function useApi<T>(path: string | null, params?: Record<string, string | number | undefined | null>) {
  const [state, setState] = useState<State<T>>({ data: null, error: null, loading: path !== null });
  const key = JSON.stringify([path, params]);

  useEffect(() => {
    if (path === null) return;
    let current = true;
    setState((previous) => ({ ...previous, loading: true, error: null }));
    apiGet<T>(path, params)
      .then((data) => current && setState({ data, error: null, loading: false }))
      .catch((error) => current && setState({ data: null, error, loading: false }));
    return () => {
      // A newer request started (the user typed again): ignore this one's answer.
      current = false;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [key]);

  return state;
}
