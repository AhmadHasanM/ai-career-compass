import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "Admin · AI Career Compass",
  robots: { index: false, follow: false },
};

export default function AdminLayout({ children }: LayoutProps<"/admin">) {
  return children;
}
