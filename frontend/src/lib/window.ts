// The frameless desktop window: who draws the window buttons, and the
// double-click that zooms from the title bar.
import { WindowToggleMaximise } from '../../wailsjs/runtime/runtime'
import { isAndroid, isMac } from './backend'

/** Windows and Linux have no system title bar, so the app draws the buttons. */
export const ownWindowButtons = !isAndroid && !isMac

export function zoomFromTitleBar(e: MouseEvent) {
  if (isAndroid || (e.target as Element).closest('button, a, input, select, label')) return
  WindowToggleMaximise()
}
