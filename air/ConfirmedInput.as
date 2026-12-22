package {
    import flash.display.Stage;
    import flash.events.Event;
    import flash.utils.ByteArray;
    import flash.utils.getTimer;

    // Native LAN still collects controller input, runs the host clock,
    // controls round transitions and decides all gameplay. Only the host's
    // actual consumed masks can advance a guest gameplay tick.
    public final class ConfirmedInput {
        private var match:OriginalMatch, send:Function, notify:Function;
        private var stage:Stage, engine:*, controller:*, im:*, decoder:*;
        private var seq:uint, turn:uint, ready:Boolean, last:uint, gapAt:int, barrier:uint;
        private var confirmed:Object={}, check:Object={},contacts:Object={};
        private var held:int, changed:int, verified:int, timers:int;
        private var lan:*, priorGap:int;
        public function ConfirmedInput(m:OriginalMatch,out:Function,notice:Function){
            match=m;send=out;notify=notice;
            stage=m.main.I.stage;
            engine=m.api(".ctrl::GameRender");
            controller=m.api(".ctrl.game_ctrls::GameCtrl").I;
            im=m.api(".win.input::InputManager").I;
            engine.addBefore(before);
            if(!m.lead){
                decoder=m.make(".win.ctrls::LockFrameClientLogic");
                lan=m.api(".win.utils::LANUtils");
                stage.addEventListener(Event.ENTER_FRAME,gate,false,15000);
                stage.addEventListener(Event.EXIT_FRAME,flush);
            }
        }
        public function begin():void{
            if(ready)return;
            turn++;seq=turn<<20;ready=true;gapAt=0;
            // The guest polls local keys every two ticks. Leave one extra
            // polling interval for that collector, so a late reply need not
            // stall the host. The guest simulation still waits for a commit.
            // Do not touch the original host's three-tick input cadence.
            if(lan){
                priorGap=int(lan.LOCK_KEYFRAME);
                if(priorGap==3)lan.LOCK_KEYFRAME=priorGap+2;
            }
        }
        public function end():void{
            if(!ready)return;
            ready=false;
            if(lan&&priorGap>0)lan.LOCK_KEYFRAME=priorGap;
            if(!match.lead)engine.isRender=true;
            held=verified=changed=timers=0;
            for(var key:String in confirmed)if(uint(key)>>20<=turn){delete confirmed[key];delete contacts[key]}
            check={};
        }
        public function dispose():void{
            end();
            engine.removeBefore(before);
            if(!match.lead){
                stage.removeEventListener(Event.ENTER_FRAME,gate);
                stage.removeEventListener(Event.EXIT_FRAME,flush);
                if(decoder)decoder.dispose();
            }
        }
        public function receive(m:Object):void{
            if(match.lead)return;
            if(m.t=="drain"){barrier=uint(m.seq);return}
            if(m.t=="nativeState"){
                if(!ready||!m.text||!/^0a[0-9a-f]{40}$/.test(m.text))return;
                var bytes:ByteArray=new ByteArray();
                for(var i:int=0;i<42;i+=2)bytes.writeByte(parseInt(m.text.substr(i,2),16));
                var frame:int=(bytes[1]<<8)|bytes[2], at:uint=seq&0xfffff;
                if(frame>at&&frame<=at+96)check[frame]=bytes;
                return;
            }
            var id:uint=uint(m.seq), round:uint=id>>>20;
            if(id<=seq||round<turn||!ready&&round==turn)return;
            if(round>turn+1||(id&0xfffff)>(round==turn?seq&0xfffff:0)+180||
               (id&0xfffff)!=1&&id!=last+1){
                notify("error","双方帧号不一致，请重新建房。");return;
            }
            last=id;confirmed[id]=int(m.pads)|(int(m.pixels)<<20);
            if(m.contact)contacts[id]=uint(m.contact);
        }
        private function flush(e:Event):void{
            if(!barrier||ready&&(barrier>>>20)==turn&&seq<barrier)return;
            send({t:"played",seq:barrier});barrier=0;
        }
        private function gate(e:Event):void{
            if(!ready||!match.running)return;
            engine.isRender=confirmed[seq+1]!==undefined;
            if(engine.isRender){gapAt=0;return}
            held++;
            if(!gapAt)gapAt=getTimer();
            else if(getTimer()-gapAt>12000){
                gapAt=0;notify("error","对方未继续推进对局，请重新建房。");
            }
        }
        private function read(s:*):int{
            return (int(s.up())<<9)|(int(s.down())<<8)|(int(s.left())<<7)|(int(s.right())<<6)|
                (int(s.attack())<<5)|(int(s.jump())<<4)|(int(s.dash())<<3)|(int(s.skill())<<2)|
                (int(s.superSkill())<<1)|int(s.special());
        }
        private function before():void{
            if(!ready||!match.running)return;
            var a:* =im.socket_input_p1,b:* =im.socket_input_p2;
            if(match.lead){
                var r:* =controller.gameRunData;
                var pixels:int=0,contact:uint=0;
                if(r&&controller.actionEnable){
                    var p:* =r.p1FighterGroup.currentFighter,q:* =r.p2FighterGroup.currentFighter;
                    if(p&&q){
                        pixels=PixelCheck.flags(p.x,p.y,q.x,q.y);
                        contact=PixelCheck.contact(p.x,p.y,q.x,q.y);
                    }
                }
                send({t:"tick",seq:++seq,pads:(read(a)<<10)|read(b),pixels:pixels,contact:contact});
                return;
            }
            if(confirmed[seq+1]===undefined)return;
            var pair:int=int(confirmed[++seq]);delete confirmed[seq];
            a.setSocketData((pair>>>10)&1023);b.setSocketData(pair&1023);
            if(contacts[seq]){
                alignContact(contacts[seq],pair>>>20);
                delete contacts[seq];
            }
            var frame:int=seq&0xfffff;
            if(check[frame]){
                inspect(check[frame],pair>>>20);delete check[frame];
            }
        }
        // The stock host is never modified. On the guest, this runs only
        // for the matching confirmed tick, before the native collision pass.
        private function alignContact(pair:uint,pixels:int):void{
            var r:* =controller.gameRunData;
            if(!r||!controller.actionEnable)return;
            var p:* =r.p1FighterGroup.currentFighter,q:* =r.p2FighterGroup.currentFighter;
            if(!p||!q||Math.abs(p.x-q.x)>128||Math.abs(p.y-q.y)>160)return;
            var x:Number=PixelCheck.matchX(p.x,pair>>>16,pixels&1);
            var u:Number=PixelCheck.matchX(q.x,pair&65535,(pixels>>2)&1);
            if(x==p.x&&u==q.x)return;
            if(x!=p.x)p.x=x;
            if(u!=q.x)q.x=u;
        }
        // Preserve sub-pixel positions when the original integer snapshot
        // already matches. If it differs, use the supplied decoder in the
        // correct round and only at the corresponding game tick.
        private function inspect(bytes:ByteArray,pixels:int):void{
            var r:* =controller.gameRunData;
            if(!r||!controller.actionEnable||bytes[3]!=r.round)return;
            var p:* =r.p1FighterGroup.currentFighter,q:* =r.p2FighterGroup.currentFighter;
            if(!p||!q)return;
            bytes.position=4;
            var seconds:int=bytes.readByte(), equal:Boolean=true;
            for each(var f:* in [p,q]){
                var hp:int=bytes.readShort(),qi:int=bytes.readShort(),x:int=bytes.readShort(),y:int=bytes.readShort();
                if(hp!=int(f.hp)||hp>0&&!f.isAlive||qi!=int(f.qi)||!PixelCheck.agrees(f.x,x,pixels&1)||
                    !PixelCheck.agrees(f.y,y,(pixels>>1)&1))equal=false;
                pixels>>=2;
            }
            // A timer-only difference does not justify snapping two fighters
            // to integer positions. Match the native controller's timer write.
            if(equal){
                if(seconds!=int(r.gameTime)){
                    r.gameTime=seconds;timers++;
                }else verified++;
                return;
            }
            bytes.position=0;decoder.receiveSyncUpdate(bytes);changed++;
        }
    }
}
