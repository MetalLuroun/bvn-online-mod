package {
    import flash.desktop.NativeApplication;
    import flash.display.*;
    import flash.events.Event;
    import flash.system.ApplicationDomain;

    // The desktop game's plugin scanner constructs each movie before the
    // title screen. Wait for the main window's first frame. The scanner can
    // release its preview movie (and its timers) before that frame.
    public final class BvnOnline extends MovieClip {
        public var CONFIG:Object={id:"bvn_online",name:"网络对战 / Online Play",
            author:"BVN Online Mod",isRunBack:true,isNeedDebug:false};
        private static const MOUNT:String="bvn.online.mod.attached";

        public function BvnOnline(){
            if(!ApplicationDomain.currentDomain.hasDefinition("net.play5d.game.bvn::MainGame"))return;
            var host:Stage;
            for each(var w:NativeWindow in NativeApplication.nativeApplication.openedWindows){
                if(!w.closed&&(!host||host.numChildren<w.stage.numChildren))host=w.stage;
            }
            register(host);
        }
        public function initPlugin(context:Object):void{
            if(context&&context.mainStage is Stage)register(context.mainStage);
        }
        public function destroy():void{}
        private function register(host:Stage):void{
            if(!host||host.hasEventListener(MOUNT))return;
            host.addEventListener(MOUNT,mounted);
            host.addEventListener(Event.ENTER_FRAME,start);
        }
        private function mounted(e:Event):void{}
        private function start(e:Event):void{
            var host:Stage=e.currentTarget as Stage;
            host.removeEventListener(Event.ENTER_FRAME,start);
            new Arena(host);
        }
    }
}
