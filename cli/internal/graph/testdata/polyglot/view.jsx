import React from "react";
import { Card } from "./card";

export function View() {
  return React.createElement(Card, null);
}

export function SameName(): string {
  return "jsx";
}
