# Context

Copilot & Claude PR review bots auto resolve review threads once they are satisfied that a given issue has been
resolved. The Codex PR review bot does not.

## Goal

Build a bun script that can automatically resolve review threads that the Codex Review Bot leaves behind and run it
before triggering a new Codex review in `./.github/workflows/pr-checks.yaml`.

## How

- Use Vercel's AI SDK: <https://ai-sdk.dev/sitemap.md>

- Connected to OpenCode for inference: <https://opencode.ai/llms.txt>
  - `OPENCODE_API_KEY` can be found in our local `.env` file and in Github Secrets as `${{ secrets.OPENCODE_API_KEY }}`.

- Consider using the TypeSafe Jev decision model: <https://docs.typesafe.ai/llms.txt>
  - ie: To ask the question: "Is this review thread resolved?"
  - Keep in mind Jev's limited context window: 64k per-request / 32k per-question
    - Unless we enable long context mode: 262k
  - Possibly use Repopack to send chunks of the repository to an LLM that can not make tool calls (such as Jev):
    <https://github.com/yamadashy/repomix>

- It's likely Jev alone will not work for us, the overall solution might use the `ToolLoopAgent` that has a "decision"
  tool that then calls Jev. Or we may find that using a specialized decision model is simply not required.

- Make calls to Github with Octokit: <https://github.com/octokit/octokit.js>

## Sketch

This is not working code but should convey a possible pattern.

This also does not follow our normal repo conventions of using the Crust CLI framework, which I would expect you to take
care of as well.

```ts
import { createOpenAICompatible } from "@ai-sdk/openai-compatible";
import { createTypeSafeAi } from "@ai-sdk/typesafe-ai";
import { experimental_decide as decide, tool, ToolLoopAgent } from "ai";
import { Octokit } from "octokit";
import { $ } from "bun";
import { z } from "zod";

const octokit = new Octokit({
  auth: Bun.env["GITHUB_TOKEN"] ? Bun.env["GITHUB_TOKEN"] : await $`gh auth token -u brad-jones`.text(),
});

// This will work for any text based model that OpenCode supports not just OpenAI ones.
// So yes we can use this will anthropic models for example. As per the docs "...every text
// model also works through the other APIs, which Console translates."
// see: https://opencode.ai/docs/console/models/#endpoints
//
// Also we do not use <https://github.com/ben-vargas/ai-sdk-provider-opencode-sdk>
// because that wraps an actual opencode server and does not work with Vercel's ToolLoopAgent very well.
// see: https://github.com/ben-vargas/ai-sdk-provider-opencode-sdk#limitations-v2-network-contract
const opencode = createOpenAICompatible({
  name: "opencode",
  baseURL: "https://opencode.ai/inference/openai/v1",
  apiKey: Bun.env["OPENCODE_API_KEY"],
});

const codexResolve = new ToolLoopAgent({
  // Any text model from: https://opencode.ai/docs/console/models
  model: opencode("deepseek-v4.1-flash"),
  tools: {
    // This decide tool simply may not be needed but I just wanted to
    // demonstrate how we might combine both a traditional LLM and a
    // decision making one.
    decide: tool({
      description: "TODO: Instructions for the main LLM would go here to understand how to use this tool.",

      // Don't assume I got this Zod schema correct, it's a bit rough and could
      // probably use a little more work to accurately represent what `experimental_decide`
      // can actually take as input.
      inputSchema: z.object({
        state: z.any(),
        questions: z.record(
          z.string(),
          z.discriminatedUnion("type", [
            z.object({
              type: z.literal("choice"),
              instructions: z.string().optional(),
              criteria: z.record(z.string(), z.string()),
            }),
            z.object({
              type: z.literal("score"),
              instructions: z.string().optional(),
              criteria: z.array(z.string()).min(1),
            }),
            z.object({ type: z.literal("box"), instructions: z.string().optional() }),
            z.object({
              type: z.literal("boolean"),
              instructions: z.string().optional(),
              criteria: z.object({
                "true": z.string().optional(),
                "false": z.string().optional(),
              }).optional(),
            }),
          ]),
        ),
      }),

      execute: async ({ state, questions }) => {
        const opencode = createTypeSafeAi({
          baseURL: "https://opencode.ai/inference/systemone/v1",
          apiKey: Bun.env["OPENCODE_API_KEY"],
        });

        return await decide({
          // Could also try: gpt-6-luna-decision & gemini-decision-1
          // see: https://opencode.ai/docs/console/models/#gpt-6-luna-decision-and-gemini-decision-1
          model: opencode.decisionModel("jev-1.16"),
          state,
          questions,
        });
      },
    }),
    getPr: tool({
      description: "TODO: Instructions for the main LLM would go here to understand how to use this tool.",
      inputSchema: z.object({ owner: z.string(), repo: z.string(), pull_number: z.number() }),
      execute: async (pr) => await octokit.rest.pulls.get(pr),
    }),
    getPrDiff: tool({
      description: "TODO: Instructions for the main LLM would go here to understand how to use this tool.",
      inputSchema: z.object({ owner: z.string(), repo: z.string(), pull_number: z.number() }),
      execute: async (pr) =>
        z.string().parse((await octokit.rest.pulls.get({ ...pr, mediaType: { format: "diff" } })).data),
    }),
    // TODO: Add other required tools, getPrReviewThreads, getPrReviews, getPrComments, getPrCommits, readFile, resolvePrReviewThread, etc.
  },
});

const result = await codexResolve.generate({
  prompt: "TODO: Write a prompt here that instructs the main LLM what to do.",
});

// The final answer from the LLM.
// By this stage hopefully the actual work has been done
// But I guess we would probably log this out to github actions (especially during the very initial runs for debugging)
console.log(result.text);
```
