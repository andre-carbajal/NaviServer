import { useCallback, useState } from 'react';

export const useCopy = (timeout: number = 2000) => {
  const [copied, setCopied] = useState(false);

  const copy = useCallback(
    async (text: string) => {
      let success = false;
      try {
        if (navigator.clipboard?.writeText) {
          await navigator.clipboard.writeText(text);
          success = true;
        }
      } catch (err) {
        console.error('Copy failed', err);
      }

      if (success) {
        setCopied(true);
        setTimeout(() => setCopied(false), timeout);
      }
      return success;
    },
    [timeout],
  );

  return { copied, copy };
};
