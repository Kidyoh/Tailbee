import { buildSearchIndex } from "@/lib/docs/search-index";

export const dynamic = "force-static";

export function GET() {
  return Response.json(buildSearchIndex(), { headers: { "Cache-Control": "public, max-age=3600" } });
}
