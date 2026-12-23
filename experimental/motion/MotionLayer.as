package {
    import flash.display.*;
    import flash.events.*;
    import flash.utils.*;
    // Two presentations of one confirmed tick. No calls to render, seek,
    // input, gameplay timers or network transport. A late pulse is discarded.
    public final class MotionLayer {
        private var sheet:MotionSet,stage:Stage,ctrl:*,engine:*;
        // Keep one cadence across neighbouring ticks. Resetting a one-shot
        // at RENDER can starve its callback under AIR. On a static frame,
        // there is no extra paint. There is no work after a short idle gap.
        private const pulse:Timer=new Timer(15);
        private var signalAge:int=-1,lastArm:int;
        private var armedTick:uint,shownTick:uint,misses:int;
        private function arm():void{
            // On some AIR clocks the pulse can repeatedly fall just outside
            // the useful window. Rephase the same timer after three misses.
            // A pause, a protected pose or a network wait breaks the streak.
            var elapsed:int=firstMs-lastArm;
            if(armedTick+1==serial&&shownTick!=armedTick&&elapsed>=23&&elapsed<=46){
                if(++misses>=3){
                    pulse.delay=pulse.delay==15?13:15;
                    misses=0;
                }
            }else misses=0;
            armedTick=serial;
            pending=serial;lastArm=firstMs;
            if(!pulse.running)pulse.start();
        }
        private var opened:int,pending:uint;
        private var useful:Boolean,promote:Boolean,eligible:Boolean;
        private var live:Boolean,failed:Boolean,enabled:int;
        private var serial:uint,target:uint,phase:int,firstMs:int;
        private var last:Array=[new PoseClock(),new PoseClock()];
        private var trails:Dictionary=new Dictionary(true);
        private var record:Function;
        public function MotionLayer(s:Stage,render:*,control:*,atlas:ByteArray,quality:int=2,observe:Function=null){
            stage=s;ctrl=control;engine=render;record=observe;
            try{
                sheet=new MotionSet(atlas);
                stage.addEventListener(Event.ENTER_FRAME,reset,false,300000);
                stage.addEventListener(Event.RENDER,present,false,-300000);
                pulse.addEventListener(TimerEvent.TIMER,insert);
                engine.addBefore(before);
                engine.addAfter(after);
                mode=quality;
            }catch(e:*){disable(e)}
        }
        public function get mode():int{return enabled}
        public function set mode(v:int):void{
            if(failed||v<0||v>2)return;
            enabled=v;stop();
        }
        private function disable(reason:*):void{
            failed=true;enabled=0;stop();
            if(record!=null)record("failed",String(reason));
        }
        private function stop():void{
            live=false;phase=0;pending=0;promote=eligible=false;pulse.reset();restore();
            misses=0;armedTick=shownTick=0;pulse.delay=15;
            PoseClock(last[0]).forget();PoseClock(last[1]).forget();
            trails=new Dictionary(true);
        }
        public function dispose():void{
            stop();
            stage.removeEventListener(Event.ENTER_FRAME,reset);
            stage.removeEventListener(Event.RENDER,present);
            pulse.removeEventListener(TimerEvent.TIMER,insert);
            engine.removeBefore(before);engine.removeAfter(after);
            if(sheet)sheet.dispose();
        }
        public function restore():void{if(sheet)sheet.restore()}
        private function before():void{
            if(!live)return;
            pending=0;promote=eligible=false;
            restore();
        }
        private function reset(e:Event):void{
            if(!live)return;
            if(sheet.showing){
                restore();
                stage.invalidate();
            }else if(eligible&&!phase&&target==serial){
                // The first drawing can be entirely stock. An intervening
                // stage refresh can still display its second drawing.
                stage.invalidate();
            }
        }
        private function allowed():Boolean{
            return enabled>0&&ctrl&&!ctrl.isGamePause&&ctrl.slowRate==0&&
                   ctrl.gameRunData&&ctrl.gameRunData.p1FighterGroup&&ctrl.gameRunData.p2FighterGroup;
        }
        private function actor(o:*):MovieClip{
            if(!o||!o.data)return null;
            var ctr:* =o.getCtrler();
            var mc:* =ctr?ctr.getMcCtrl():null;
            if(!mc||!mc.getAction()||mc.getAction().isDashing||(o.isCross&&!o.isAllowBeHit))return null;
            var wrapper:* =mc.getFighterMc();
            var main:MovieClip=wrapper?wrapper.mc as MovieClip:null;
            if(!main||!main.visible||main.alpha==0||main.stage!=stage||!sheet.knows(main,o.data.id))return null;
            // The atlas also has zero root offsets through the full dash,
            // including the lead-in and recovery after isDashing goes false.
            if(!sheet.hasLayers(main))return null;
            return main;
        }
        private function after():void{
            if(!enabled)return;
            try{
                if(!allowed()){if(live)stop();return}
                var r:* =ctrl.gameRunData;
                serial++;phase=0;opened=getTimer();pending=0;promote=eligible=false;signalAge=-1;
                if(!actor(r.p1FighterGroup.currentFighter)&&!actor(r.p2FighterGroup.currentFighter)){
                    live=false;PoseClock(last[0]).forget();PoseClock(last[1]).forget();return;
                }
                live=true;
                stage.invalidate();
            }catch(err:*){disable(err)}
        }
        private function insert(e:TimerEvent):void{
            var now:int=getTimer();
            if(enabled!=2||stage.frameRate>=55||now-lastArm>96){
                pending=0;pulse.stop();return;
            }
            if(!live||!pending||pending!=serial||phase)return;
            var age:int=now-firstMs;
            if(age<11)return;
            pending=0;signalAge=age;
            // The first presentation can trail a network confirmation by
            // 12-16 ms. Leave at least 3 ms before the next nominal tick.
            if(age>22||now-opened>30)return;
            promote=true;
            stage.invalidate();
            e.updateAfterEvent();
        }
        private function present(e:Event):void{
            if(!live)return;
            try{
                var now:int=getTimer();
                // In an online round AIR frequently repaints on its own
                // before the pulse runs. Reuse that presentation exactly once.
                if(!phase&&eligible&&target==serial&&enabled==2&&stage.frameRate<55){
                    var age:int=now-firstMs;
                    // A natural second RENDER may be 31-34ms from confirmation
                    // while still only 16ms from the first visible drawing.
                    if(age>=11&&age<=22&&now-opened<=(promote?30:34)){
                        shownTick=serial;
                        phase=1;pending=0;eligible=false;signalAge=age;
                    }else if(age>22||now-opened>34)eligible=false;
                }
                promote=false;
                var valid:Boolean=paint(phase);
                if(!phase&&valid&&enabled==2&&target!=serial&&stage.frameRate<55){
                    target=serial;firstMs=now;
                    eligible=useful&&now-opened<=18&&getTimer()-now<4;
                    if(eligible)arm();
                }
            }catch(err:*){disable(err)}
        }
        private function choose(o:*,extra:int,history:PoseClock):int{
            var main:MovieClip=actor(o);
            if(!main){history.forget();return -1}
            // The stock player skips the first drawing on run startup and
            // reaches it on subsequent loops. Keep its first step untouched.
            if(main.currentLabel=="走"&&o.getCtrler().getMcCtrl().getFighterMc().getCurrentFrameCount()==1){
                history.forget();
                return 0;
            }
            // Repeated confirmed frames, hit-stop and network waits must
            // hold the last presentation. Never restart an arc on a hold.
            var sameMain:Boolean=history.main===main&&history.frame==main.currentFrame;
            var which:int=extra;
            if(sameMain&&history.extra==1&&!extra){
                sheet.gather(main,-1);
                if(sheet.motion==history.stamp)which=1;
            }
            var draws:int=sheet.gather(main,which);
            var fresh:Boolean=!sameMain||sheet.motion!=history.stamp;
            history.main=main;history.frame=main.currentFrame;
            history.stamp=sheet.motion;history.extra=which;
            history.changed=sheet.available;
            if(fresh&&!which&&history.changed>0)useful=true;
            return draws;
        }
        private function clones(p:*,q:*,extra:int):int{
            if(!ctrl.gameState)return 0;
            var draws:int=0;
            for each(var obj:* in ctrl.gameState.getGameSprites()){
                if(!obj||obj===p||obj===q||
                   getQualifiedClassName(obj)!="net.play5d.game.bvn.fighter::FighterAttacker")continue;
                var owner:* =obj.getOwner();
                if(owner!==p&&owner!==q)continue;
                var main:MovieClip=actor(owner),sub:MovieClip=obj.getDisplay() as MovieClip;
                if(!main||!sub||!sub.visible||sub.alpha==0||sub.stage!==stage||main.contains(sub))continue;
                var node:int=sheet.cloneNode(main,sub);
                if(node<1)continue;
                var current:int=sub.currentFrame;
                var which:int=extra||trails[sub]===current?1:0;
                draws+=sheet.gather(main,which,node,sub);
                if(!which&&sheet.available>0)useful=true;
                trails[sub]=which?current:0;
            }
            return draws;
        }
        // Can also be exercised synchronously by the offline equivalence probe.
        public function paint(extra:int):Boolean{
            restore();
            if(!live||!allowed())return false;
            var start:int=getTimer();
            useful=false;sheet.begin();
            var r:* =ctrl.gameRunData;
            var a:int=choose(r.p1FighterGroup.currentFighter,extra,last[0]);
            var b:int=choose(r.p2FighterGroup.currentFighter,extra,last[1]);
            var c:int=clones(r.p1FighterGroup.currentFighter,r.p2FighterGroup.currentFighter,extra);
            sheet.commit();
            if(record!=null)record("paint",[serial,extra,a,b,getTimer(),sheet.missed,last[0].changed,last[1].changed,
                last[0].frame,last[1].frame,last[0].extra,last[1].extra,c,sheet.relocated,sheet.detached,
                start-opened,getTimer()-start,useful,signalAge]);
            return a>=0||b>=0||c>0;
        }
    }
}
import flash.display.MovieClip;
internal final class PoseClock {
    public var main:MovieClip;
    public var frame:int,stamp:uint,extra:int,changed:int;
    public function forget():void{main=null;frame=stamp=extra=changed=0}
}
