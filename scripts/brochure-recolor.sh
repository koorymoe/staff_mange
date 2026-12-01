#!/bin/bash
# recolor2.sh in out — الخلفية الرمادية المتصلة ← كحلي، والكتابة الغامقة فوكها ← فاتح. الصور والمربعات الملونة ما تنمس.
in=$1; out=$2; t=$(mktemp -d); sz=$(identify -format %wx%h "$in"); W=${sz%x*}; H=${sz#*x}
draw=""
for p in "$((W/2)),$((H-8))" "$((W/2)),8" "$((W/4)),$((H-8))" "$((3*W/4)),$((H-8))" "$((W/4)),8" "$((3*W/4)),8" "$((W-120)),$((H/2))" "160,$((H/2))"; do
  x=${p%,*}; y=${p#*,}
  c=$(convert "$in" -colorspace HSL -format "%[fx:p{$x,$y}.g<0.12 && p{$x,$y}.b>0.62 && p{$x,$y}.b<0.95 ? 1 : 0]" info:)
  [ "$c" = "1" ] && draw="$draw color $x,$y floodfill"
done
convert "$in" -fuzz 9% -fill '#00ff01' -draw "$draw" $t/f.png
convert $t/f.png -fuzz 1% -fill white -opaque '#00ff01' -fill black +opaque white $t/bg.png
convert $t/bg.png -morphology Dilate Disk:5 $t/near.png
convert "$in" -colorspace HSL -channel G -separate +channel -threshold 16% -negate $t/lowsat.png
convert "$in" -colorspace HSL -channel B -separate +channel -threshold 62% -negate $t/dark.png
convert $t/near.png $t/lowsat.png -compose multiply -composite $t/dark.png -compose multiply -composite \( $t/bg.png -negate \) -compose multiply -composite $t/tx.png
convert "$in" \( -size $sz xc:'#071630' \) $t/bg.png -composite \( -size $sz xc:'#e6ecf7' \) $t/tx.png -composite "$out"
rm -rf $t
