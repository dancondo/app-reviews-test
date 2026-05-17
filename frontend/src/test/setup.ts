import { beforeEach } from "vitest";

export class MockEventSource {
  static instances: MockEventSource[] = [];

  url: string;
  onmessage: ((e: MessageEvent) => void) | null = null;
  onerror:   ((e: Event) => void) | null        = null;
  onopen:    ((e: Event) => void) | null        = null;
  closed = false;

  constructor(url: string) {
    this.url = url;
    MockEventSource.instances.push(this);
  }

  close() {
    this.closed = true;
  }

  static latest(): MockEventSource {
    const inst = MockEventSource.instances[MockEventSource.instances.length - 1];
    if (!inst) throw new Error("no EventSource instance has been constructed yet");
    return inst;
  }
}

beforeEach(() => {
  MockEventSource.instances = [];
});

(globalThis as unknown as { EventSource: typeof MockEventSource }).EventSource =
  MockEventSource;
