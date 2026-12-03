import type { SseMessage } from "./types";

export class SseParser {
  private buffer = "";

  push(chunk: string): SseMessage[] {
    this.buffer += chunk;
    const messages: SseMessage[] = [];
    let separator = this.nextSeparator(this.buffer);
    while (separator !== -1) {
      const raw = this.buffer.slice(0, separator);
      this.buffer = this.buffer.slice(separator).replace(/^\r?\n\r?\n/, "");
      const message = parseSseBlock(raw);
      if (message) messages.push(message);
      separator = this.nextSeparator(this.buffer);
    }
    return messages;
  }

  flush(): SseMessage[] {
    if (!this.buffer.trim()) {
      this.buffer = "";
      return [];
    }
    const message = parseSseBlock(this.buffer);
    this.buffer = "";
    return message ? [message] : [];
  }

  private nextSeparator(text: string): number {
    const lf = text.indexOf("\n\n");
    const crlf = text.indexOf("\r\n\r\n");
    if (lf === -1) return crlf;
    if (crlf === -1) return lf;
    return Math.min(lf, crlf);
  }
}

export function parseSseBlock(block: string): SseMessage | undefined {
  const lines = block.split(/\r?\n/);
  const dataLines: string[] = [];
  const message: SseMessage = { data: "" };
  let hasField = false;

  for (const line of lines) {
    if (!line || line.startsWith(":")) {
      continue;
    }
    const index = line.indexOf(":");
    const field = index === -1 ? line : line.slice(0, index);
    let value = index === -1 ? "" : line.slice(index + 1);
    if (value.startsWith(" ")) value = value.slice(1);
    hasField = true;
    switch (field) {
      case "id":
        message.id = value;
        break;
      case "event":
        message.event = value;
        break;
      case "data":
        dataLines.push(value);
        break;
      case "retry": {
        const retry = Number(value);
        if (Number.isFinite(retry)) message.retry = retry;
        break;
      }
      default:
        break;
    }
  }

  if (!hasField) return undefined;
  message.data = dataLines.join("\n");
  return message;
}
