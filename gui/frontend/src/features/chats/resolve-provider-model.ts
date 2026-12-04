/** The one field of a model list the picker and the provider switch need to choose an id. */
export interface ProviderModelCandidate {
  readonly id: string;
}

/**
 * The model to settle on after the provider changes: keep the current model when the new
 * provider offers it, else its discovery default, else the first model. `null` means the
 * provider offers nothing (a disabled provider or a failed list request).
 *
 * Shared by the composer picker (`createChatAcpCatalog.fetchModels`) and the provider switch,
 * so the picker and the session always land on the same model.
 */
export function resolveModelForProvider(
  models: readonly ProviderModelCandidate[],
  currentModel: string,
  discoveryDefault: string,
): string | null {
  if (models.some((entry) => entry.id === currentModel)) {
    return currentModel;
  }
  if (models.some((entry) => entry.id === discoveryDefault)) {
    return discoveryDefault;
  }
  return models[0]?.id ?? null;
}
