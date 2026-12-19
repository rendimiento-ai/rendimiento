import { request } from "./cliente";

/** The welcome page's "right now": runs going on and the latest releases, by app name only. */
export interface PublicActivity {
  running: { app: string; status: "queued" | "running"; deploy: boolean; since: string }[];
  recent: { app: string; number: number; at: string; rollbackOf?: number; verifyStatus?: string; automatic?: boolean }[];
}

export default {
  publicActivity: () => request<PublicActivity>("GET", "/api/public/activity"),
};
