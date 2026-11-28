#!/usr/bin/env bash
set -euo pipefail

tag=$1
kind=$2
assets=$3
notes=$4
cd "$assets"
sha256sum -c release-manifest.sha256

# A failed upload leaves a draft. Resume it without replacing any bytes.
views=$(gh api --paginate "repos/$GH_REPO/releases?per_page=100" --jq \
  ".[] | select(.tag_name == \"$tag\") | {id,draft,prerelease}")
if [[ -z $views ]]; then
  args=(--verify-tag --draft --title "$tag" --notes-file "$notes")
  if [[ $kind == prerelease ]]; then args+=(--prerelease); fi
  gh release create "$tag" "${args[@]}"
fi

info=$(gh release view "$tag" --json databaseId,isDraft,isPrerelease)
[[ $(jq -r .isPrerelease <<< "$info") == "$([[ $kind == prerelease ]] && echo true || echo false)" ]]
draft=$(jq -r .isDraft <<< "$info")
uploaded=$(gh api --paginate "repos/$GH_REPO/releases/$(jq -r .databaseId <<< "$info")/assets?per_page=100" --jq '.[] | [.name,.digest] | @tsv')
missing=()
for file in *; do
  hash=$(sha256sum "$file")
  expected="sha256:${hash%% *}"
  actual=$(awk -F '\t' -v name="$file" '$1 == name { print $2 }' <<< "$uploaded")
  if [[ -z $actual && $draft == true ]]; then
    missing+=("$file")
  elif [[ $actual != "$expected" ]]; then
    echo "::error::Release asset $file is missing or has a conflicting digest."
    exit 1
  fi
done
if (( ${#missing[@]} )); then
  gh release upload "$tag" "${missing[@]}"
fi

# Verify GitHub's stored digests before making the release public.
digest=$(sha256sum release-manifest.sha256)
gh api --paginate "repos/$GH_REPO/releases/$(jq -r .databaseId <<< "$info")/assets?per_page=100" \
  --jq '.[] | [.digest,.name] | @tsv' | sed 's/^sha256://;s/\t/  /' | sort > ../uploaded.sha256
diff -u <({ cat release-manifest.sha256; printf '%s  release-manifest.sha256\n' "${digest%% *}"; } | sort) ../uploaded.sha256
if [[ $draft == true ]]; then
  if [[ $kind == stable ]]; then
    latest=$(gh api "repos/$GH_REPO/releases/latest" --jq .tag_name)
    if [[ $(printf '%s\n' "$latest" "$tag" | sort -V | tail -1) != "$tag" ]]; then
      echo "::error::A newer stable release already exists ($latest)."
      exit 1
    fi
    gh release edit "$tag" --draft=false --latest
  else
    gh release edit "$tag" --draft=false --latest=false
  fi
fi
gh release view "$tag" --json url,isDraft | jq -er 'select(.isDraft == false) | .url' | tee -a "$GITHUB_STEP_SUMMARY"
