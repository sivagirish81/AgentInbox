import { BrokerClient } from "../client/brokerClient.js";
import { getRunbookStatusInputSchema } from "../schemas/runbook.js";

export async function getRunbookStatusTool(client: BrokerClient, input: unknown) {
  const parsed = getRunbookStatusInputSchema.parse(input);
  const data = await client.getRunbookStatus(parsed.job_id);
  const brokerSummary = typeof data.summary === "string" ? data.summary : undefined;

  return {
    summary: brokerSummary ?? `Fetched status for ${parsed.job_id}`,
    data
  };
}
