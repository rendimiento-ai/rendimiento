import { useCallback, useEffect, useRef, useState } from "react";
import { DE_VUELTA } from "../conexion";

// The period belongs to the response. Never put the previous chart under a
// new selection, even on the render before the new effect starts. A manual
// refresh and a background poll may finish in the opposite order.
export function usePeriod<P extends string | number, T>(period: P, load: (period: P, force?: boolean) => Promise<T>) {
  const [result, setResult] = useState<{ period: P; data?: T; error?: unknown }>();
  const [refreshing, setRefreshing] = useState(false);
  const latest = useRef(0);
  const request = useCallback(async (force = false) => {
    const id = ++latest.current;
    setRefreshing(force);
    try {
      const data = await load(period, force);
      if (id === latest.current) setResult({ period, data });
    } catch (error) {
      if (id === latest.current) setResult({ period, error });
    } finally {
      if (id === latest.current) setRefreshing(false);
    }
  }, [period, load]);

  const reload = useCallback(() => { void request(); }, [request]);
  useEffect(() => {
    reload();
    const timer = window.setInterval(reload, 60000);
    window.addEventListener(DE_VUELTA, reload);
    return () => {
      latest.current++;
      window.clearInterval(timer);
      window.removeEventListener(DE_VUELTA, reload);
    };
  }, [reload]);

  const current = result?.period === period ? result : undefined;
  return {
    data: current?.data, error: current?.error, refreshing, reload,
    refresh: () => request(true),
    setData: (data: T) => {
      latest.current++;
      setRefreshing(false);
      setResult({ period, data });
    },
  };
}
