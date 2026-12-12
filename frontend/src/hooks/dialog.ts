import { useEffect, useRef } from "react";

// Opens and closes the dialog given ref as a modal, which only its methods can do, to match open.
export function useModal(open: boolean) {
  const ref = useRef<HTMLDialogElement>(null);

  useEffect(() => {
    if (open) ref.current?.showModal();
    else ref.current?.close();
  }, [open]);

  return ref;
}
