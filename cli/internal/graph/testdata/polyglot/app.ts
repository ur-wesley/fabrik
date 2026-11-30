import { Widget } from "@ui/widget";
import { SameName, helper } from "./util";

export interface Service {
  run(id: string): Widget;
}

export class App implements Service {
  count: number = 0;

  run(id: string): Widget {
    this.count++;
    const w = new Widget(id);
    w.render();
    helper();
    return w;
  }
}

export function SameName(): string {
  return "ts";
}
