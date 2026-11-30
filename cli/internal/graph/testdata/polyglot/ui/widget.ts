export class Widget {
  constructor(private id: string) {}

  render(): string {
    return this.id;
  }
}
