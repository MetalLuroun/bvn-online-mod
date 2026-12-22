package {
    // The original state codec truncates coordinates towards zero. At
    // 927.975 and 928.000 two peers display the same pixel, but applying
    // a full integer correction would also truncate unrelated HP and qi.
    public final class PixelCheck {
        private static function bit(x:Number):int{return x>=0&&Math.round(x)>int(x)?1:0}
        public static function flags(x1:Number,y1:Number,x2:Number,y2:Number):int{
            return bit(x1)|(bit(y1)<<1)|(bit(x2)<<2)|(bit(y2)<<3);
        }
        public static function agrees(local:Number,whole:int,roundUp:int):Boolean{
            return int(local)==whole||(whole>=0&&local>=0&&Math.round(local)==whole+roundUp);
        }
        // In the supplied builds, overlap resolution sometimes differs by
        // half a twip. Use absolute coordinates, never modulo the screen.
        public static function contact(x:Number,y:Number,u:Number,v:Number):uint{
            if(!(x>=0&&x<=1638&&u>=0&&u<=1638&&Math.abs(x-u)<=112&&Math.abs(y-v)<=144))return 0;
            return uint((Math.round(x*40)<<16)|Math.round(u*40));
        }
        public static function matchX(local:Number,units:uint,up:int):Number{
            var x:Number=units/40;
            // 106.499999... is below the pixel boundary, although encoding
            // it in half-twips gives 106.5. Keep the host's rounding bit.
            if(units%40==20&&!up)x-=0.00000001;
            var error:Number=Math.abs(local-x);
            // Do not quantise already-matching coordinates. A larger
            // discrepancy belongs to the stock state update, not this hint.
            if(!(error<=8)||error<0.02&&Math.round(x)==Math.round(local))return local;
            return x;
        }
    }
}
