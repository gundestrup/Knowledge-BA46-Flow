// A local stand-in for Ollama. It answers the metadata endpoints and records
// every request that carries document content, so the suite can assert that
// nothing is sent to a cloud model before the user consents.

import { createServer } from "node:http";

export const CLOUD_MODEL = "e2e-remote:cloud";
export const EMBED_MODEL = "e2e-embed";

const MODELS = {
  [CLOUD_MODEL]: { capabilities: ["completion"], remote_host: "e2e.invalid" },
  [EMBED_MODEL]: { capabilities: ["embedding"] },
};

export async function startFakeOllama(port) {
  const content = [];
  const reply = (path, model) => {
    switch (path) {
      case "/api/tags":
        return { models: Object.keys(MODELS).map((name) => ({ name })) };
      case "/api/show":
        return (
          MODELS[model] && {
            ...MODELS[model],
            model_info: { "e2e.context_length": 32768 },
          }
        );
      case "/api/generate":
        content.push(model);
        return { response: '{"title":"E2E","tags":["e2e"]}', done: true };
      case "/api/embed":
        content.push(model);
        return { embeddings: [[0.5, 0.5]] };
    }
  };
  const server = createServer(async (request, response) => {
    let body = "";
    for await (const chunk of request) body += chunk;
    const answer = reply(request.url, body && JSON.parse(body).model);
    response.writeHead(answer ? 200 : 404, {
      "Content-Type": "application/json",
    });
    response.end(JSON.stringify(answer ?? { error: "not found" }));
  });
  await new Promise((resolve) => server.listen(port, "127.0.0.1", resolve));
  return {
    content,
    close: () => {
      server.closeAllConnections();
      return new Promise((resolve) => server.close(resolve));
    },
  };
}
