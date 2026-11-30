import { api } from "@/lib/api";
import type { Asset } from "@/lib/types";

export async function loadAllAssets(): Promise<Asset[]> {
  const types = ["root_domain", "ip", "subdomain", "app", "service", "endpoint"];
  const groups = await Promise.all(types.map(async (type) => {
    const assets: Asset[] = [];
    while (true) {
      const page = await api.assets(type, 200, assets.length);
      assets.push(...page.assets);
      if (!page.assets.length || assets.length >= page.total) return assets;
    }
  }));
  return groups.flat();
}
