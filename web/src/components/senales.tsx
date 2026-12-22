import { useState } from "react";
import { api } from "../api";
import { usePoll } from "./ui";

type EstadoSenales = ReturnType<typeof usePoll<Awaited<ReturnType<typeof api.senales>>>>;

/** The switch of what this installation sends once a week, and the "fine" to the bell's reminder, with what failed. */
export function useCambiarSenales(setData: EstadoSenales["setData"]) {
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<unknown>();
  const enviar = async (cambio: { encendidas?: boolean; avisoVisto: boolean }) => {
    setBusy(true);
    setErr(undefined);
    try { setData(await api.putSenales(cambio)); } catch (e) { setErr(e); } finally { setBusy(false); }
  };
  return {
    busy,
    err,
    cambiar: (encendidas: boolean) => enviar({ encendidas, avisoVisto: true }),
    visto: () => enviar({ avisoVisto: true }),
  };
}
