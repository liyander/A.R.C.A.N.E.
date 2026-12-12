import { http } from "@/lib/http";

export type RedteamTest = { id: number; name: string; technique_id: string; objective: string; procedure: string; expected_result: string; cleanup: string; risk: "low" | "medium" | "high" };
export type Campaign = { id: number; name: string; objective: string; targets: string[]; test_ids: number[] };
export type CampaignRun = { id: number; campaign_id: number; task_id: number; baseline_run_id: number | null; task_status: string; created_at: string };
export type RunResult = { test_id: number; status: "unassessed" | "passed" | "failed" | "inconclusive"; evidence: string };

export const redteam = {
  tests: async () => (await http<{ tests: RedteamTest[] }>("/redteam/tests")).tests,
  saveTest: (test: Omit<RedteamTest, "id"> & { id?: number }) => http<RedteamTest>(test.id ? `/redteam/tests/${test.id}` : "/redteam/tests", { method: test.id ? "PUT" : "POST", body: JSON.stringify(test) }),
  deleteTest: (id: number) => http<void>(`/redteam/tests/${id}`, { method: "DELETE" }),
  campaigns: async () => (await http<{ campaigns: Campaign[] }>("/redteam/campaigns")).campaigns,
  saveCampaign: (campaign: Omit<Campaign, "id"> & { id?: number }) => http<Campaign>(campaign.id ? `/redteam/campaigns/${campaign.id}` : "/redteam/campaigns", { method: campaign.id ? "PUT" : "POST", body: JSON.stringify(campaign) }),
  deleteCampaign: (id: number) => http<void>(`/redteam/campaigns/${id}`, { method: "DELETE" }),
  launch: (id: number, baseline_run_id: number | null = null) => http<{ id: number; task_id: number }>(`/redteam/campaigns/${id}/launch`, { method: "POST", body: JSON.stringify({ baseline_run_id }) }),
  runs: async () => (await http<{ runs: CampaignRun[] }>("/redteam/runs")).runs,
  results: async (id: number) => (await http<{ results: RunResult[] }>(`/redteam/runs/${id}/results`)).results,
  saveResult: (id: number, result: RunResult) => http<RunResult>(`/redteam/runs/${id}/results`, { method: "PUT", body: JSON.stringify(result) }),
};
