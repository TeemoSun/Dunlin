/**
 * Client-side file saving for the transfer queue. Nothing here persists user
 * content: blobs live only in memory until the browser's download starts.
 */

/** Triggers a client-side save of an in-memory blob via an object URL. */
export function saveBlob(blob: Blob, filename: string): boolean {
  try {
    if (typeof URL === 'undefined' || typeof URL.createObjectURL !== 'function') {
      return false;
    }
    const url = URL.createObjectURL(blob);
    const link = document.createElement('a');
    link.href = url;
    link.download = filename;
    link.rel = 'noopener';
    document.body.appendChild(link);
    link.click();
    document.body.removeChild(link);
    // Let the browser start reading the object URL before revoking it.
    window.setTimeout(() => URL.revokeObjectURL(url), 0);
    return true;
  } catch {
    return false;
  }
}

/**
 * Hands a URL to the browser's own downloader. Used for the fallback path
 * where the file is too large (or this browser cannot stream) to hold in
 * memory: progress, pause and resume are unavailable on this path.
 */
export function handToBrowser(url: string, filename: string): boolean {
  try {
    const link = document.createElement('a');
    link.href = url;
    link.download = filename;
    link.rel = 'noopener';
    document.body.appendChild(link);
    link.click();
    document.body.removeChild(link);
    return true;
  } catch {
    return false;
  }
}
