// Shared layout state: the sidebar is a full panel, an icon rail, or a
// drawer depending on the screen width and the page.
export const layout = $state({ sidebarOpen: matchMedia('(min-width: 1313px)').matches });

export function toggleSidebar() {
  layout.sidebarOpen = !layout.sidebarOpen;
}
