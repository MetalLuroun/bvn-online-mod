package {
    import net.play5d.game.bvn.win.input.GameSocketInput;

    // Only used by the online host. Server logic caches [f, f+gap), then
    // advances to f+1 BEFORE reading. A fresh controller writes each pad
    // gap-1 times. A subsequent write before the next send can only come
    // from the previous round's cache. Keep the current keys in that case.
    public final class OnlinePad extends GameSocketInput {
        private var clock:Object, host:Boolean;
        public function OnlinePad(shared:Object,local:Boolean){
            super();
            clock=shared;host=local;
        }
        override public function getSocketData():int{
            if(host)clock.one=clock.two=int(clock.settings.LOCK_KEYFRAME)-1;
            return super.getSocketData();
        }
        // Only the host's before-render commit uses this path. The native
        // three-frame collector keeps its separate cache and pacing duties.
        public function applyFrame(mask:int):void{super.setSocketData(mask)}
        override public function setSocketData(msg:int):void{
            if(host?clock.one>0:clock.two>0){
                if(host)clock.one--;else clock.two--;
                super.setSocketData(msg);
            }else clock.blocked++;
        }
    }
}
