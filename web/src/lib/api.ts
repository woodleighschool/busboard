import { client } from "@lib/api-client/client.gen";

export * from "@lib/api-client/sdk.gen";
export type * from "@lib/api-client/types.gen";

client.setConfig({ credentials: "same-origin" });
