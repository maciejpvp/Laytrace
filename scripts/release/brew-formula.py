"""Render the existing binary formula from GoReleaser's verified checksum list."""
import sys
from pathlib import Path

version, checksums, base_url = sys.argv[1:]
digest = {name: sha for sha, name in (line.split() for line in Path(checksums).read_text().splitlines())}
print(f'''class Laytrace < Formula
  desc "Visualize Pulumi previews and AWS CDK changes"
  homepage "https://github.com/maciejpvp/Laytrace"
  version "{version}"
  license "MIT"''')
for platform, block in [("darwin", "on_macos"), ("linux", "on_linux")]:
    print(f"\n  {block} do")
    for arch, group in [("arm64", "on_arm"), ("amd64", "on_intel")]:
        name = f"laytrace_{version}_{platform}_{arch}.tar.gz"
        print(f'''    {group} do
      url "{base_url}/{name}"
      sha256 "{digest[name]}"
    end''')
    print("  end")
print('''
  def install
    bin.install "laytrace"
    pkgshare.install "LICENSE"
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/laytrace --version")
  end
end''')
