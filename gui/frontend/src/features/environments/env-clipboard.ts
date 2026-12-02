import { toast } from 'solid-sonner';

/** Copies text and reports the outcome with a toast. */
export function copyToClipboard(text: string, label: string): void {
  void navigator.clipboard
    ?.writeText(text)
    .then(() => {
      toast.success(`Copied ${label}`);
    })
    .catch(() => {
      toast.error('Copy failed');
    });
}
